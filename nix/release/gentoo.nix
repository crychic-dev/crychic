{
  lib,
  writeShellApplication,
  coreutils,
  findutils,
  gawk,
  gh,
  git,
  jq,
  crychic-unwrapped,
  overlay,
}:
let
  inherit (crychic-unwrapped) version versionInfo;
in
writeShellApplication {
  name = "gentoo-release";
  meta.platforms = lib.platforms.linux;
  runtimeInputs = [
    coreutils
    findutils
    gawk
    gh
    git
    jq
  ];
  runtimeEnv = {
    BRANCH = if versionInfo.channel == "" then "stable" else versionInfo.channel;
    OVERLAY_FILES = overlay;
    RELEASE_VERSION = version;
    BUILD_NUMBER = versionInfo.buildNumber;
  };
  text = builtins.readFile ../../scripts/release/gentoo-release;
}
