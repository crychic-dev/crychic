{
  lib,
  stdenvNoCC,
  pkgsBuildBuild,
  pingwink-unwrapped,
}:

let
  tarballRoot = "pingwink-${pingwink-unwrapped.version}-${stdenvNoCC.hostPlatform.parsed.kernel.name}-${stdenvNoCC.hostPlatform.parsed.cpu.name}";
in
pkgsBuildBuild.stdenvNoCC.mkDerivation (finalAttrs: {
  pname = "pingwink-tarball";
  inherit (finalAttrs.passthru.unwrapped) version;

  __structuredAttrs = true;

  nativeBuildInputs = with pkgsBuildBuild; [
    gnutar
    gzip
  ];

  buildCommand = ''
    root=${tarballRoot}
    install -Dm755 ${lib.getExe finalAttrs.passthru.unwrapped} "$root/bin/pingwink"
    install -Dm644 -t "$root/share/applications" \
      ${finalAttrs.passthru.unwrapped.desktopItem}/share/applications/*.desktop
    install -Dm644 ${../assets/logo/pingwink.svg} \
      "$root/share/icons/hicolor/scalable/apps/${finalAttrs.passthru.unwrapped.appID}.svg"
    install -Dm644 ${../assets/logo/pingwink-symbolic.svg} \
      "$root/share/icons/hicolor/symbolic/apps/${finalAttrs.passthru.unwrapped.appID}-symbolic.svg"
    install -Dm644 ${../LICENSE} "$root/share/licenses/pingwink/LICENSE"

    mkdir $out
    TZ=UTC tar --sort=name \
      --mtime="@$SOURCE_DATE_EPOCH" \
      --owner=0 --group=0 --numeric-owner \
      -cf - "$root" | gzip -n > $out/pingwink.tar.gz
  '';

  passthru.unwrapped = pingwink-unwrapped;
})
