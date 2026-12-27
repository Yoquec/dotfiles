# https://git.sr.ht/~whynothugo/way-secure
#
# TODO: drop for `pkgs.way-secure` once it is in nixpkgs.
# https://github.com/NixOS/nixpkgs/pull/605708
{
  fetchFromSourcehut,
  installShellFiles,
  lib,
  rustPlatform,
}:
rustPlatform.buildRustPackage (finalAttrs: {
  pname = "way-secure";
  version = "0.2.1";

  __structuredAttrs = true;

  src = fetchFromSourcehut {
    owner = "~whynothugo";
    repo = "way-secure";
    tag = "v${finalAttrs.version}";
    hash = "sha256-fUK5y4U/g3nGnGSPwHykAok0VfddY4Sp/QItd3u5Ers=";
  };

  cargoHash = "sha256-QzPJPUQjwAtqJiCqQM8lmtdxQDOLTsZrIIpjkyKNDNI=";

  nativeBuildInputs = [ installShellFiles ];

  postInstall = ''
    installManPage "$src/way-secure.1"
  '';

  doInstallCheck = true;

  installCheckPhase = ''
    runHook preInstallCheck
    "$out/bin/way-secure" --help
    runHook postInstallCheck
  '';

  meta = {
    description = "Helper for creating Wayland security contexts";
    homepage = "https://git.sr.ht/~whynothugo/way-secure";
    license = lib.licenses.isc;
    mainProgram = "way-secure";
    platforms = lib.platforms.linux;
  };
})
