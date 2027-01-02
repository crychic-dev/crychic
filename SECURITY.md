# Security

## Reporting a vulnerability

Report security issues privately via [GitHub Security Advisories](https://github.com/crychic-dev/crychic/security/advisories/new).

## 1. Verify build provenance

Official releases, Canary builds, and signed Linux repository packages carry GitHub SLSA provenance attestations. Verify an artifact against Sigstore and inspect the signing workflow and source commit with [GitHub CLI](https://cli.github.com/):

```sh
gh attestation verify <file> --repo crychic-dev/crychic
```

For offline verification of multiple files:

```sh
gh attestation verify SHA256SUMS --repo crychic-dev/crychic
sha256sum -c SHA256SUMS --ignore-missing
```

## 2. Reproduce a package locally

Build any tagged release on Linux with Nix:

```sh
nix build github:crychic-dev/crychic/<tag>#<target>
```

| Target | Flake attribute | Verification |
| --- | --- | --- |
| Linux AppImage, `.deb`, `.tar.gz`, `.pkg.tar.zst` | `crychic-{appimage,deb,tarball,pacman}-{x86_64,aarch64}-linux` | Matches the published file's SHA-256 |
| Windows installer | `crychic-setup-{x86_64,aarch64}-windows` | Matches the published file's SHA-256 |
| macOS DMG | `crychic-dmg-aarch64-darwin` | Matches the published file's SHA-256 (deterministic ad-hoc signature) |
| Linux RPM | `crychic-rpm-{x86_64,aarch64}-linux` | `rpm2cpio` payload matches; RPM repo packages add a GPG header via `rpmsign` |
| Linux Flatpak | `crychic-flatpak-{x86_64,aarch64}-linux` | App directory matches before GPG-signed OSTree export |
| Android APK | `crychic-apk-aarch64-android` | Matches unsigned APK; verify the release certificate with `apksigner verify --print-certs` |
| iOS IPA | `crychic-ipa-aarch64-ios` | Matches the published file's SHA-256 when built with the matching Apple `iphoneos-sdk` |

## 3. Release pipeline and signing keys

```mermaid
flowchart LR
  dist["Build (.github/workflows/dist.yml)\nLinux Nix sandbox for all 5 platforms\nPinned flake.lock, go.sum & vendored modules"]
  -->|"import-dist"| pub["Sign & Publish (release.yml · ci.yml · repositories.yml)\nDedicated per-channel signing keys\nImmutable releases & GitHub SLSA attestation"]
```

| Scope | Key / fingerprint |
| --- | --- |
| Auto-updater feeds and manifests | [`mldsa65-ed25519`](internal/update/update.go) |
| APT, RPM, Pacman, Slackware, Flatpak (GPG `nistp384`) | `38EA AC94 6801 6352 55F3 CCA0 BD1A 3F59 8ECA B5B4` |
| Android APK certificate (SHA-256) | `1cac13071b543bc49337f9bef33c997544811b71e34f4664431d477ca4c0bb44` |
| F-Droid repository (SHA-256) | `CD9AB1E2DB893D4822B4419FB3426B9CA7CBFCF857F0F4CC29C202C274FFA173` |
| Nix binary cache (Cachix) | `crychic.cachix.org-1:4m+TnbPI+CZ0NxH4elwl8YWX/9HdtwnvxgDVUdrw0cI=` |

Web reference: [crychic.moe/verify](https://crychic.moe/verify/).
