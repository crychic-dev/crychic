{ self, lib, ... }:
{
  perSystem =
    {
      config,
      pkgs,
      distribution,
      ...
    }:
    {
      # Release builds, cross-compiled by Go.
      _module.args.distribution =
        lib.genAttrs
          [
            "x86_64-linux"
            "aarch64-linux"
            "x86_64-windows"
            "aarch64-windows"
            "aarch64-darwin"
          ]
          (
            crossSystem:
            (import pkgs.path {
              localSystem = pkgs.stdenv.buildPlatform;
              inherit crossSystem;
            }).callPackage
              ./unwrapped.nix
              {
                forDistribution = true;
                commit = self.shortRev or self.dirtyShortRev or "";
              }
          );

      packages = {
        pingwink-unwrapped = pkgs.callPackage ./unwrapped.nix {
          commit = self.shortRev or self.dirtyShortRev or "";
        };
        pingwink = pkgs.callPackage ./package.nix { inherit (config.packages) pingwink-unwrapped; };
        pingwink-pkgbuild = pkgs.callPackage ./arch-pkgbuild.nix {
          inherit (config.packages) pingwink-unwrapped;
          tarballX86_64 = distribution.x86_64-linux.tarball;
          tarballAarch64 = distribution.aarch64-linux.tarball;
        };
        default = config.packages.pingwink;
        dist = pkgs.linkFarm "pingwink-${config.packages.pingwink-unwrapped.version}-dist" (
          lib.concatMap (unwrapped: unwrapped.releases) (lib.attrValues distribution)
          ++ [
            {
              name = "PKGBUILD";
              path = "${config.packages.pingwink-pkgbuild}/PKGBUILD";
            }
          ]
        );
      }
      // lib.mapAttrs' (crossSystem: lib.nameValuePair "pingwink-unwrapped-${crossSystem}") distribution
      // lib.concatMapAttrs (
        crossSystem: unwrapped:
        lib.optionalAttrs unwrapped.stdenv.hostPlatform.isDarwin {
          "pingwink-app-${crossSystem}" = unwrapped.app;
          "pingwink-dmg-${crossSystem}" = unwrapped.dmg;
        }
        // lib.optionalAttrs unwrapped.stdenv.hostPlatform.isLinux {
          "pingwink-deb-${crossSystem}" = unwrapped.deb;
          "pingwink-tarball-${crossSystem}" = unwrapped.tarball;
        }
      ) distribution;

      overlayAttrs = {
        inherit (config.packages) pingwink;
      };
    };
}
