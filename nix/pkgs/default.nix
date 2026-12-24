{ pkgs, sourceInfo }:

pkgs.lib.makeScope pkgs.newScope (self: {
  crychic = self.callPackage ./crychic/package.nix { };
  crychic-unwrapped = self.callPackage ./crychic/unwrapped.nix { inherit sourceInfo; };
  crychic-app = self.callPackage ../dist/darwin/app.nix { };
  inherit (self.crychic-unwrapped) nsgo;

  # image-webp 0.2.4 in glycin 2.2.3 corrupts animated WebP after background
  # disposal before an opaque lossy frame (image-rs/image-webp#178, fixed in
  # 0.2.5). Drop once nixpkgs' glycin-loaders ships image-webp >= 0.2.5.
  glycin-loaders =
    let
      patch = ./glycin-loaders/image-webp-0.2.5.patch;
    in
    pkgs.glycin-loaders.overrideAttrs (old: {
      patches = (old.patches or [ ]) ++ [ patch ];
      cargoDeps = pkgs.rustPlatform.fetchCargoVendor {
        inherit (old) pname version src;
        patches = (old.patches or [ ]) ++ [ patch ];
        hash = "sha256-yy34bj3RJIgJoEU2gj5b4I662hpMrp/bq0UpapP8pts=";
      };
    });

  libdmg-hfsplus = self.callPackage ./libdmg-hfsplus/package.nix { };
  appimage-type2-runtime = self.callPackage ./appimage-type2-runtime/package.nix { };
})
