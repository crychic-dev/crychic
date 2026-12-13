# Proposal

## Why

The local branch and the official repository diverged at 1f4ccc3. The working tree already integrates work up to 40365e2 without a merge commit. Replaying all upstream commits would replace local features and import a different visible UI. Synchronize the next 29 commits through 7c96ac5 by responsibility, not by directory or commit prefix.

## What Changes

- Bring in the upstream Matrix services and tests, preserving local session, space, timeline and profile ownership. Include optional protected storage, observed connection status, device trust, backup choice, room commands and room creation.
- Match upstream's Go replacements, checksums, Nix vendor hash and embedded resource inputs. Include the public image service; update the default and invalid in-memory cache budget from 100 to 128 MiB without resetting valid choices.
- Keep existing startup and visible UI unchanged. Record the exact integration work still needed for startup unlocking, media, pointer behavior, settings, commands and room creation. Do not migrate a real profile, activate secret storage from the current entry point, or introduce alternate UI paths.

## Capabilities

### New Capabilities

- `matrix/local-protection`: local key handling, optional system storage and persisted token protection.
- `matrix/session-security`: device trust, connection observations and shared room key backup preferences.
- `matrix/room-operations`: room creation and room-scoped bot commands.
- `media/public-images`: cached public assets and in-memory defaults.

### Modified Capabilities

None. At service planning time the OpenSpec baseline was empty. The shared rules under `openspec/specs/` continue to apply.

## Impact

Changes touch Go and Nix dependency inputs, embedded resources, configuration, state, Matrix services and tests. The optional service argument preserves existing calls. An opted-in storage migration changes persisted data; service availability is not desktop activation. Existing renderer sources, translations, UI preferences for message properties, executable wiring, branch and index remain intact.
