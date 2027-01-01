{
  stdenvNoCC,
  replaceVars,
  runCommand,
  rpm,
  dpkg,
  crychic-unwrapped,
  deb,
}:
let
  target = stdenvNoCC.hostPlatform.parsed.cpu.name;
  spec = replaceVars ../../../assets/contrib/rpm/crychic.spec.in {
    inherit deb;
    version = crychic-unwrapped.versionInfo.debianVersion;
    inherit (crychic-unwrapped.meta) description;
  };
in
runCommand "crychic-${crychic-unwrapped.version}-rpm"
  {
    nativeBuildInputs = [
      rpm
      dpkg
    ];
    allowedReferences = [ ];
  }
  ''
    export HOME=$PWD
    rpmbuild --define "_dbpath $PWD/db" --define "_tmppath $TMPDIR" --define "_rpmformat 4" --define "_binary_payload w6.xzdio" --define "_topdir $PWD" --target ${target} -bb ${spec}
    install -Dm644 RPMS/${target}/*.rpm "$out/crychic.rpm"
  ''
