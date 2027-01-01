{
  lib,
  replaceVars,
  runCommand,
  unwrapped,
  dmg,
  channels,
  targetChannels,
}:
let
  inherit (unwrapped) version releasePrefix;
  inherit (unwrapped.versionInfo) channel shortVersion buildNumber;
  tokenFor = name: "crychic" + lib.optionalString (name != "") "@${name}";
  conflictsFor =
    ch: lib.concatMapStringsSep ",\n    " (name: "\"${name}\"") (map tokenFor (lib.remove ch channels));
  url =
    if channel == "canary" then
      "https://updates.crychic.moe/canary/${version}/${releasePrefix}.dmg"
    else
      "https://updates.crychic.moe/m/https://github.com/crychic-dev/crychic/releases/download/v${version}/${releasePrefix}.dmg";
  renderCask =
    ch:
    let
      token = tokenFor ch;
      cask = replaceVars ../../assets/contrib/homebrew/crychic.rb.in {
        inherit
          token
          shortVersion
          buildNumber
          url
          ;
        conflicts = conflictsFor ch;
        # Computed at build time.
        hash = null;
      };
    in
    ''
      substitute ${cask} "$out/${token}.rb" --subst-var hash
    '';
in
runCommand "crychic-${version}-cask" { } (
  ''
    hash=$(sha256sum ${dmg}/Crychic.dmg | cut -d' ' -f1)
    export hash
    mkdir $out
  ''
  + lib.concatMapStrings renderCask targetChannels
)
