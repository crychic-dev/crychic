{
  lib,
  callPackage,
  distribution,
}:

let
  inherit (distribution.x86_64-linux) unwrapped;
  repositories = callPackage ./repositories.nix { inherit distribution; };
  # Most stable first: a release is also promoted to every channel after its own.
  channels = [
    ""
    "beta"
    "canary"
  ];
  targetChannels = lib.drop (lib.lists.findFirstIndex (
    channel: channel == unwrapped.versionInfo.channel
  ) null channels) channels;
  cask = callPackage ./homebrew.nix {
    inherit (distribution.aarch64-darwin) unwrapped dmg;
    inherit channels targetChannels;
  };
  gentoo = callPackage ./gentoo.nix { inherit distribution channels targetChannels; };
  filesFor =
    target:
    let
      platform = unwrapped.stdenv.hostPlatform;
      os = if platform.isDarwin then "macos" else unwrapped.os;
      arch = if platform.isAarch64 then "arm64" else "x64";
      inherit (target) unwrapped;
    in
    {
      linux = [
        {
          name = "${unwrapped.releasePrefix}.AppImage";
          updateTarget = "${os}_${arch}:appimage";
          path = "${target.appimage}/crychic.AppImage";
        }
        {
          name = "${unwrapped.releasePrefix}.deb";
          updateTarget = "${os}_${arch}:deb";
          path = "${target.deb}/crychic.deb";
        }
        {
          name = "${unwrapped.releasePrefix}.tar.gz";
          downloadTarget = "${os}_${arch}:tarball";
          path = "${target.tarball}/crychic.tar.gz";
        }
        {
          name = "${unwrapped.releasePrefix}.pkg.tar.zst";
          updateTarget = "${os}_${arch}:pacman";
          path = "${target.pacman}/crychic.pkg.tar.zst";
        }
      ];
      windows = [
        {
          name = "${unwrapped.releasePrefix}-setup.exe";
          updateTarget = "${os}_${arch}:setup";
          path = "${target.setup}/crychic-setup.exe";
        }
      ];
      darwin = [
        {
          name = "${unwrapped.releasePrefix}.dmg";
          updateTarget = "${os}_${arch}:dmg";
          path = "${target.dmg}/Crychic.dmg";
        }
      ];
      # sign-android adds the signed APK at release time.
      android = [ ];
      # Signed ad hoc; AltStore and SideStore sign it again.
      ios = [
        {
          name = "${unwrapped.releasePrefix}.ipa";
          path = "${target.ipa}/crychic.ipa";
        }
      ];
    }
    .${unwrapped.os};
  files =
    lib.concatMap filesFor (lib.attrValues distribution)
    ++ lib.optionals (unwrapped.versionInfo.channel == "") (
      map
        (name: {
          inherit name;
          path = "${repositories}/${name}";
        })
        (
          [
            "crychic.json"
            "crychic-${unwrapped.versionInfo.archVersion}-x86_64-1.txz"
          ]
          ++ map (arch: "crychic-${unwrapped.versionInfo.archVersion}_1.${arch}.xbps") [
            "x86_64"
            "aarch64"
          ]
        )
    );
in
{
  inherit cask gentoo repositories;
  entries = map (item: { inherit (item) name path; }) files;
  downloads = map (item: {
    file = item.name;
    target = item.downloadTarget or item.updateTarget;
  }) (builtins.filter (item: item ? downloadTarget || item ? updateTarget) files);
  updates = map (item: {
    file = item.name;
    target = item.updateTarget;
  }) (builtins.filter (item: item ? updateTarget) files);
}
