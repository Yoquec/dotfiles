// Neovide-style cursor smear for ghostty (needs the cursor uniforms of 1.3+).
//
// Ghostty keeps drawing its own cursor, which lands on the destination cell
// at once. This shader only adds the body that stretches back to where the
// cursor came from and then catches up, so no cursor setting has to change
// and the glyph under the cursor stays ghostty's business.
//
// The motion is neovide's (src/renderer/cursor_renderer/mod.rs): the four
// corners travel independently, each on a critically damped spring, and the
// more a corner faces the direction of travel the sooner it arrives.
//
// One difference cannot be closed from a shader: ghostty only exposes the
// previous and the current cursor, so every move starts from the previous
// cell at rest, where neovide would carry on from wherever the corners were.
//
// Parts are adapted from MIT-licensed work, on the terms in this repository's
// LICENSE:
//   - corner timing and spring: Copyright (c) 2023 Neovide Contributors
//   - sdQuad: Copyright (c) 2019 Inigo Quilez

// Named after, and defaulting to, neovide's `neovide_cursor_*` settings.
const float ANIMATION_LENGTH = 0.150;
// Used instead for hops of up to two cells along a line, i.e. typing.
const float SHORT_ANIMATION_LENGTH = 0.040;
// 0.0 moves all corners together, 1.0 lets the leading ones arrive at once.
const float TRAIL_SIZE = 1.0;
// Width of the antialiased edge, in pixels.
const float EDGE_SOFTNESS = 1.0;

// Corners in the order top-left, top-right, bottom-right, bottom-left, as
// offsets from a cursor rect's origin in units of its size. A rect's xy is
// its top-left corner and it extends towards -y.
const vec2 CORNER_OFFSETS[4] = vec2[4](
    vec2(0.0, 0.0), vec2(1.0, 0.0), vec2(1.0, -1.0), vec2(0.0, -1.0)
);
// The direction each corner points in, away from the centre.
const vec2 CORNER_DIRECTIONS[4] = vec2[4](
    vec2(-1.0, 1.0), vec2(1.0, 1.0), vec2(1.0, -1.0), vec2(-1.0, -1.0)
);

// Ghostty hands colours over sRGB-encoded, but shaders work on linear values.
vec3 srgbToLinear(vec3 c) {
    return mix(c / 12.92, pow((c + 0.055) / 1.055, vec3(2.4)), step(vec3(0.04045), c));
}

// Share of its path a corner still has ahead of it, `t` seconds into a move
// lasting `duration`: a critically damped spring released from rest, tuned
// as in neovide's animation_utils.rs.
float remaining(float t, float duration) {
    if (duration <= 0.0) return 0.0;
    float wt = 4.0 * t / duration;
    return (1.0 + wt) * exp(-wt);
}

// Signed distance to a quadrilateral, negative inside. Adapted from Inigo
// Quilez's polygon distance: https://iquilezles.org/articles/distfunctions2d/
float sdQuad(vec2 p, vec2 v[4]) {
    float d = dot(p - v[0], p - v[0]);
    float s = 1.0;
    for (int i = 0, j = 3; i < 4; j = i, i++) {
        vec2 e = v[j] - v[i];
        vec2 w = p - v[i];
        vec2 b = w - e * clamp(dot(w, e) / max(dot(e, e), 1e-6), 0.0, 1.0);
        d = min(d, dot(b, b));
        bvec3 c = bvec3(p.y >= v[i].y, p.y < v[j].y, e.x * w.y > e.y * w.x);
        if (all(c) || all(not(c))) s = -s;
    }
    return s * sqrt(d);
}

void mainImage(out vec4 fragColor, in vec2 fragCoord) {
    fragColor = texture(iChannel0, fragCoord / iResolution.xy);

    vec4 cur = iCurrentCursor;
    vec4 prev = iPreviousCursor;
    float t = iTime - iTimeCursorChange;

    // No smear for a hidden cursor, for the hollow one of an unfocused
    // window, before there is a previous cursor, or once the springs have
    // settled.
    if (iCursorVisible == 0 || iFocus == 0) return;
    if (cur.z <= 0.0 || cur.w <= 0.0 || prev.z <= 0.0 || prev.w <= 0.0) return;
    if (t > 3.0 * max(ANIMATION_LENGTH, SHORT_ANIMATION_LENGTH)) return;

    vec2 from[4];
    vec2 to[4];
    float alignment[4];
    vec2 boundsMin = vec2(1e9);
    vec2 boundsMax = vec2(-1e9);
    float alignmentMin = 1e9;
    float alignmentMax = -1e9;
    for (int i = 0; i < 4; i++) {
        from[i] = prev.xy + CORNER_OFFSETS[i] * prev.zw;
        to[i] = cur.xy + CORNER_OFFSETS[i] * cur.zw;
        boundsMin = min(boundsMin, min(from[i], to[i]));
        boundsMax = max(boundsMax, max(from[i], to[i]));

        vec2 travel = to[i] - from[i];
        float travelled = length(travel);
        alignment[i] = travelled > 0.0 ? dot(travel / travelled, CORNER_DIRECTIONS[i]) : 0.0;
        alignmentMin = min(alignmentMin, alignment[i]);
        alignmentMax = max(alignmentMax, alignment[i]);
    }

    // The smear never leaves the box around both cursors.
    if (any(lessThan(fragCoord, boundsMin - EDGE_SOFTNESS)) ||
        any(greaterThan(fragCoord, boundsMax + EDGE_SOFTNESS))) return;

    // Ghostty's own cursor, and the glyph under it, stay on top.
    if (fragCoord.x >= cur.x && fragCoord.x < cur.x + cur.z &&
        fragCoord.y > cur.y - cur.w && fragCoord.y <= cur.y) return;

    // The cell size is not exposed. A block or underline cursor is as wide
    // as its cell; for a bar the width is estimated from the height.
    float cellHeight = max(cur.w, prev.w);
    float cellWidth = max(max(cur.z, prev.z), 0.55 * cellHeight);

    float leading = ANIMATION_LENGTH * clamp(1.0 - TRAIL_SIZE, 0.0, 1.0);
    float alignmentRange = alignmentMax - alignmentMin;

    vec2 corners[4];
    for (int i = 0; i < 4; i++) {
        vec2 travel = to[i] - from[i];
        bool isShortHop = abs(travel.x) <= 2.001 * cellWidth && abs(travel.y) < 0.5;

        // 0.0 for the corner trailing the furthest behind, 1.0 for the one
        // furthest ahead.
        float rank = alignmentRange > 0.0
            ? (alignment[i] - alignmentMin) / alignmentRange
            : 1.0;
        float animationLength = isShortHop
            ? min(ANIMATION_LENGTH, SHORT_ANIMATION_LENGTH)
            : mix(ANIMATION_LENGTH, leading, rank);

        corners[i] = to[i] - travel * remaining(t, animationLength);
    }

    float coverage = clamp(0.5 - sdQuad(fragCoord, corners) / EDGE_SOFTNESS, 0.0, 1.0);
    vec4 cursorColor = iCurrentCursorColor;
    // The frame is premultiplied, so an opaque smear also takes the alpha
    // to one over a translucent background.
    fragColor = mix(fragColor, vec4(srgbToLinear(cursorColor.rgb), 1.0), coverage * cursorColor.a);
}
