{
  lib,
  stdenvNoCC,
  replaceVars,
  dpkg,
  crychic-unwrapped,
  crychic-ffmpeg-portable,
  portableFFmpeg,
  crychic-tinyasr-portable,
  portableTinyASR,
}:

stdenvNoCC.mkDerivation (finalAttrs: {
  pname = "crychic-deb";
  inherit (finalAttrs.passthru.unwrapped) version;

  __structuredAttrs = true;

  nativeBuildInputs = [ dpkg ];
  allowedReferences = [ ];

  buildCommand = ''
    root=crychic
    install -Dm755 ${lib.getExe finalAttrs.passthru.unwrapped} $root/opt/crychic/crychic
  ''
  + portableFFmpeg.install {
    dir = "$root/opt/crychic";
    licenses = "$root/usr/share/doc/crychic/ffmpeg";
  }
  + portableTinyASR.install {
    dir = "$root/opt/crychic";
    licenses = "$root/usr/share/doc/crychic/tinyasr";
  }
  + ''
    mkdir -p $root/usr/bin
    ln -s /opt/crychic/crychic $root/usr/bin/crychic
  ''
  + (finalAttrs.passthru.unwrapped.linuxFiles finalAttrs.passthru.unwrapped.appID).installDesktopFiles "$root/usr"
  + ''
    install -d $root/usr/share/doc/crychic
    cat ${../../../LICENSE} ${finalAttrs.passthru.unwrapped}/share/licenses/crychic/THIRD_PARTY_NOTICES.txt \
      > $root/usr/share/doc/crychic/copyright

    mkdir $root/DEBIAN
    (cd $root && find opt usr -type f -exec md5sum {} + | sort -k 2 > DEBIAN/md5sums)
    substitute ${finalAttrs.passthru.control} $root/DEBIAN/control \
      --subst-var-by installedSize $(du -sk --exclude=DEBIAN $root | cut -f1)

    mkdir $out
    dpkg-deb --root-owner-group --build $root $out/crychic.deb
  '';

  passthru = {
    unwrapped = crychic-unwrapped;
    control = replaceVars ../../../assets/contrib/debian/control.in {
      version = finalAttrs.passthru.unwrapped.versionInfo.debianVersion;
      # Debian and Go name these architectures alike.
      architecture = stdenvNoCC.hostPlatform.go.GOARCH;
      inherit (finalAttrs.passthru.unwrapped.meta) description;
      # Measured at build time.
      installedSize = null;
    };
    ffmpeg = crychic-ffmpeg-portable;
    tinyasr = crychic-tinyasr-portable;
  };
})
