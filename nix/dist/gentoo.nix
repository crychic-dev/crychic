{
  lib,
  replaceVars,
  runCommand,
  distribution,
  channels,
  targetChannels,
}:
let
  inherit (distribution.x86_64-linux.unwrapped) version versionInfo;
  inherit (versionInfo) channel buildNumber;
  packageFor = name: "crychic-bin" + lib.optionalString (name != "") "-${name}";
  url =
    if channel == "canary" then
      "https://updates.crychic.moe/canary/${version}"
    else
      "https://github.com/crychic-dev/crychic/releases/download/v${version}";
  tarball = system: {
    name = "${distribution.${system}.unwrapped.releasePrefix}.tar.gz";
    path = "${distribution.${system}.tarball}/crychic.tar.gz";
  };
  amd64 = tarball "x86_64-linux";
  arm64 = tarball "aarch64-linux";
  renderPackage =
    name:
    let
      package = packageFor name;
      ebuild = replaceVars ../../assets/contrib/gentoo/crychic-bin.ebuild.in {
        amd64 = "${url}/${amd64.name}";
        arm64 = "${url}/${arm64.name}";
        blockers = lib.concatMapStringsSep " " (other: "!net-im/${packageFor other}") (
          lib.remove name channels
        );
      };
    in
    ''
      install -Dm644 ${ebuild} "$out/net-im/${package}/${package}-${buildNumber}.ebuild"
      cp Manifest "$out/net-im/${package}/"
    '';
in
# Portage only accepts numeric versions, so ebuilds carry the build number.
runCommand "crychic-${version}-gentoo" { } (
  ''
    dist() {
      echo "DIST $1 $(stat -Lc %s "$2") BLAKE2B $(b2sum <"$2" | cut -d' ' -f1) SHA512 $(sha512sum <"$2" | cut -d' ' -f1)"
    }
    {
      dist ${amd64.name} ${amd64.path}
      dist ${arm64.name} ${arm64.path}
    } | LC_ALL=C sort >Manifest
    mkdir -p "$out"
    cp -r --no-preserve=mode ${../../assets/contrib/gentoo/overlay}/. "$out"
  ''
  + lib.concatMapStrings renderPackage targetChannels
)
