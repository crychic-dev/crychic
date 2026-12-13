{
  pkgsBuildBuild,
  pingwink-unwrapped,
  tarballX86_64,
  tarballAarch64,
}:

pkgsBuildBuild.stdenvNoCC.mkDerivation (finalAttrs: {
  pname = "pingwink-pkgbuild";
  inherit (pingwink-unwrapped) version;

  __structuredAttrs = true;

  buildCommand = ''
    sha256_x86_64=$(sha256sum ${tarballX86_64}/pingwink.tar.gz | cut -d' ' -f1)
    sha256_aarch64=$(sha256sum ${tarballAarch64}/pingwink.tar.gz | cut -d' ' -f1)

    mkdir $out
    substitute ${../assets/contrib/arch/PKGBUILD.in} $out/PKGBUILD \
      --subst-var-by version ${finalAttrs.version} \
      --subst-var-by homepage "${pingwink-unwrapped.meta.homepage}" \
      --subst-var-by description "${pingwink-unwrapped.meta.description}" \
      --subst-var-by appID ${pingwink-unwrapped.appID} \
      --subst-var-by sha256_x86_64 "$sha256_x86_64" \
      --subst-var-by sha256_aarch64 "$sha256_aarch64"
  '';
})
