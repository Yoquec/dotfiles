# https://github.com/matheusAle/paseo-better-annotations
{
  fetchFromGitHub,
  lib,
  nix-update-script,
  stdenvNoCC,
}:
stdenvNoCC.mkDerivation (finalAttrs: {
  pname = "paseo-better-annotations";
  # Held back: 1.1.0 needs Paseo 0.23.0, and nixos-26.11 has 0.22.4.
  version = "1.0.0";

  src = fetchFromGitHub {
    owner = "matheusAle";
    repo = "paseo-better-annotations";
    tag = "v${finalAttrs.version}";
    hash = "sha256-aVdWI6+GnIlbDGqElNmHoX8hXmoBoHCxpAy9rtjlxOM=";
  };

  dontConfigure = true;
  dontBuild = true;
  dontFixup = true;

  # Paseo compiles the sources itself: the plugin is its source tree.
  installPhase = ''
    runHook preInstall
    cp -r . $out
    runHook postInstall
  '';

  # TODO: remove the regex once the version is no longer held back.
  passthru.updateScript = nix-update-script {
    extraArgs = [
      "--version-regex"
      "^v?(1\\.0\\.\\d+)$"
    ];
  };

  meta = {
    description = "Paseo plugin to comment on parts of an agent's answer and send the comments with the next message";
    homepage = "https://github.com/matheusAle/paseo-better-annotations";
    license = lib.licenses.mit;
    platforms = lib.platforms.all;
  };
})
