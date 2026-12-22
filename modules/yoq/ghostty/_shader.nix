# Neovide-like cursor smear shader for ghostty, with Neovide's defaults.
# https://github.com/neovide/neovide/blob/main/src/renderer/cursor_renderer/mod.rs#L86-L108
{
  ghostty,
  glslang,
  stdenvNoCC,
  ...
}:
stdenvNoCC.mkDerivation {
  pname = "cursor-smear-shader";
  version = "0.1.0";

  src = ./shader.glsl;
  dontUnpack = true;
  dontFixup = true;

  nativeBuildInputs = [ glslang ];

  # Compiled behind ghostty's own prelude to reproduce load
  # errors during the build.
  buildPhase = ''
    runHook preBuild

    {
      cat ${ghostty.src}/src/renderer/shaders/shadertoy_prefix.glsl
      # Report errors with the line numbers of the shader itself.
      echo '#line 1'
      cat $src
    } > shader.frag
    glslang -V --target-env vulkan1.2 -S frag -o shader.spv shader.frag

    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    cp $src $out
    runHook postInstall
  '';
}
