# Dependencies and distribution Specification

## Purpose

Preserve product identity, reproducible inputs and verifiable release artifacts independently of upstream tracking. Use [E5](../../architecture/conventions/spec.md), [V6–V7](../../acceptance/verification/spec.md) and [U1–U4](../../maintenance/upstream/spec.md).

## Requirements

### Requirement: B1. One product across entry points

The executable, modules, packaging and automation SHALL agree on Pingwink. Keep `pingwink` as the module and command, `moe.ity.pingwink` as the installed identity, `REPOSITORY` as the project link source and `VERSION` as the release version source. Reconcile `version.go`, `cmd/pingwink/nsgo.yaml`, desktop metadata, icons, activation, storage and Nix flags. Do not turn a change of host into a new user identity. Retain AGPL notices, real upstream attribution and license obligations for shipped assets and dependencies.

Keep English and Simplified Chinese source strings in `internal/locales`. Regenerate the catalog through its declared generator, never by hand. Review translated labels, accessible names, placeholders, expansion and error paths in the affected workflow.

#### Scenario: The project host changes

- **WHEN** a new build updates project links
- **THEN** the installed identity, profile, launch behavior and version remain independent of the hosting address

### Requirement: B2. Review effective dependencies

A dependency change SHALL identify the reason, old and new resolved revisions including replacements, affected APIs, callers, migrations, licenses, platform costs and recovery constraints. Review added transitive work and the effect on package size, idle resources or latency where relevant. Use the same rule for a standalone bump and an upstream pick. Match `go.mod`, `go.sum`, embedded inputs and the vendor hash in `nix/unwrapped.nix`. Do not incidentally refresh the lock, toolchain or unrelated modules.

The project's flake, command manifest, tagged builds and release packaging must use compatible inputs. No import, replacement, generation, test fixture, build or release step may rely on `refs/`, an untracked cache or developer state. Check the clean source set, not just the checkout.

#### Scenario: A dependency offers a new platform feature

- **WHEN** only one backend supports the feature
- **THEN** inspect its actual consumer and fallback and distinguish the dependency update, integration and verified target support

### Requirement: B3. Separate releases from maintenance

A release SHALL identify the exact Pingwink revision, target, version and artifacts. Review `nix/`, CI, release automation and changelog selection together. Inspect the actual launcher, metadata, expected files and checksums. Keep generated distribution files apart from input assets. A package build is not proof of launch or native behavior. Record which targets were built, installed and exercised, including loader requirements.

Use only the intended `v<VERSION>` tags for product releases. Crychic tracking tags under `crychic/` must not trigger publication or delimit release notes. Before the first tracking tag, establish that both the release workflow and changelog tool exclude it from release selection. A trigger filter alone is insufficient. Publish only with separate authorization and never replace an already published release.

#### Scenario: A tracking batch lands between releases

- **WHEN** a changelog is generated for the next product version
- **THEN** its range still starts at the previous product release, includes applicable changes on both sides of the tracking tag and publishes no maintenance release
