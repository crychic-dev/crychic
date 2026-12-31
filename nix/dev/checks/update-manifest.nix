{
  lib,
  runCommand,
  sign-updates,
  download-manifest,
  jq,
  distribution,
  releaseFiles,
  yq-go,
  crychic-unwrapped,
}:
let
  # A clean commit, which the sandbox's source has not.
  release =
    p:
    p.override {
      sourceInfo = {
        lastModifiedDate = "20270101000000";
        shortRev = "3fb3e75";
      };
    };
  unwrapped = release crychic-unwrapped;
  sign = sign-updates.override {
    crychic-unwrapped = unwrapped;
    releaseFiles = releaseFiles.override {
      distribution = lib.mapAttrs (_: target: { unwrapped = release target.unwrapped; }) distribution;
    };
  };
  files = map (a: a.file) sign.artifacts;
in
runCommand "crychic-update-manifest-check"
  {
    nativeBuildInputs = [
      sign
      download-manifest
      jq
      unwrapped.nsgo
      yq-go
    ];
  }
  ''
    mkdir assets
    for file in ${lib.escapeShellArgs files}; do
      echo "$file" > "assets/$file"
    done
    export RELEASE_VERSION=1.2.3 BUILD_NUMBER=2027.101.1
    echo tarball > assets/client.tar.gz
    echo rpm > assets/signed.rpm
    download-manifest beta https://example.org/pkg/v1.2.3 linux_x64:tarball=assets/client.tar.gz > downloads.json
    jq -e --arg sha "$(sha256sum assets/client.tar.gz | cut -d' ' -f1)" '
      .format == 1 and .version == "1.2.3" and .build == "2027.101.1" and .channel == "beta" and
      .files == [{target:"linux_x64", kind:"tarball", url:"https://example.org/pkg/v1.2.3/client.tar.gz", size:8, sha256:$sha}]
    ' downloads.json
    if download-manifest beta https://example.org linux_arm64:rpm=missing; then exit 1; fi
    if download-manifest beta https://example.org linux_x64:rpm=assets/signed.rpm linux_x64:rpm=assets/signed.rpm; then exit 1; fi
    echo 'Release notes' > notes.md
    NSGO_UPDATES_KEY=$(nsgo keygen -hybrid | sed -n 's/^secret: //p')
    export NSGO_UPDATES_KEY
    sign-updates assets notes.md https://example.org/release
    cd assets
    yq -e '
      .version == "${unwrapped.version}" and
      .build == "${unwrapped.versionInfo.buildNumber}" and
      (.channel // "") == "${unwrapped.versionInfo.channel}" and
      ([.targets[][]] | length) == ${toString (builtins.length files)}
    ' nsgo-update.yaml
    sign-updates --channel canary --output ../canary-manifest.yaml . ../notes.md https://example.org/release
    yq -e '.version == "${unwrapped.version}" and .build == "${unwrapped.versionInfo.buildNumber}" and .channel == "canary"' ../canary-manifest.yaml
    cp nsgo-update.yaml original.yaml
    mv ${lib.escapeShellArg (builtins.head files)} missing.asset
    if sign-updates . ../notes.md https://example.org/release; then exit 1; fi
    cmp original.yaml nsgo-update.yaml
    touch "$out"
  ''
