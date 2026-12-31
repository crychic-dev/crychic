{
  lib,
  writeShellApplication,
  awscli2,
  coreutils,
  gh,
  gnugrep,
  gnused,
  yq-go,
  download-manifest,
  releaseFiles,
  sign-android,
  sign-updates,
  publish-feed,
  expired-builds,
  crychic-unwrapped,
  dist,
}:
let
  inherit (crychic-unwrapped) version versionInfo;
in
writeShellApplication {
  name = "publish-release";
  meta.platforms = lib.platforms.linux;
  runtimeInputs = [
    awscli2
    coreutils
    gh
    gnugrep
    gnused
    yq-go
    download-manifest
    sign-android
    sign-updates
    publish-feed
    expired-builds
  ];
  runtimeEnv = {
    FEED = if versionInfo.channel == "" then "release" else versionInfo.channel;
    FEEDS = "https://updates.crychic.moe";
    RELEASE_VERSION = version;
    BUILD_NUMBER = versionInfo.buildNumber;
    DIST = dist;
    DOWNLOADS = lib.concatMapStringsSep "\n" (a: "${a.target}=${a.file}") releaseFiles.downloads;
  };
  text = builtins.readFile ../../scripts/release/publish-release;
}
