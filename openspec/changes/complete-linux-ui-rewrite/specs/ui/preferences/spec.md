# Settings and compatibility

## Purpose

Provide complete, navigable settings at all widths without conflating account facts, local choices and the state of a device.

## ADDED Requirements

### Requirement: Different routes to the same settings
Settings SHALL show categories beside content when space permits and navigate through pages with Back when compact. The index SHALL expose profile, appearance, notifications, privacy, security, storage, devices, server, development where enabled and About. Each route SHALL preserve the active task and return destination.

#### Scenario: Reading while changing appearance
- **WHEN** the user opens Appearance, scrolls, changes polarity and enlarges text while the page is open
- **THEN** the selected control, focused field, reading offset and dirty form remain available without a forced return to categories or a new request

#### Scenario: Privacy and security entry
- **WHEN** a user follows either privacy or security access
- **THEN** the common destination retains access to preview rules, typing, receipts, ignored users, invitation blocking, device and key operations, and Back returns to the initiating route

### Requirement: Evidence-based security
The application SHALL distinguish workspace access from current device trust, identity signatures, changed master keys, local protection and observed connection status. It MUST NOT infer a verified connection for another origin or report protection from a successful login.

#### Scenario: Restored but unverified
- **WHEN** a restored account lacks current signature evidence
- **THEN** the workspace remains accessible without a false verified label, and device and identity details expose current evidence and available verification actions

#### Scenario: Connection or provider changes
- **WHEN** the homeserver changes or local protection cannot be confirmed
- **THEN** server settings distinguish HTTP, unconfirmed HTTPS, verified, certificate error and unknown for the intended origin; account security distinguishes disabled, protected and unknown local storage

### Requirement: Backup and device actions
The backup control SHALL report the account choice separately from upload readiness, handle partial failure and retain recovery access. The user SHALL have explicit, capability-checked paths for import, export, verification, renaming and signing out devices.

#### Scenario: First synchronization or partial update
- **WHEN** the preference has not been read successfully after sync, or one of the paired updates fails
- **THEN** the client never claims activation merely from the switch position, displays the actual known outcome and a current actionable failure, and does not block recovery when uploads are off

#### Scenario: Device list or export changes
- **WHEN** the asynchronous device list resolves, a target disappears or an export passphrase confirmation differs
- **THEN** only available actions for current devices can run, a destructive action identifies its target, and mismatched confirmation creates no export

### Requirement: Durable independent preferences
The six Appearance settings defined in the Pingwink delta and independent storage, window, filtering, directory, media, presence, privacy and delivery choices SHALL survive restart. An unreadable file MUST NOT be silently overwritten.

#### Scenario: Existing independent settings
- **WHEN** a Pingwink installation has an explicit memory limit of 100 MiB
- **THEN** updating one preference preserves that limit and unrelated settings without inspecting another client's data

#### Scenario: Memory and disk budgets
- **WHEN** the memory preference is missing, invalid or explicitly changed via 64, 128, 256 or 512 MiB choices
- **THEN** the default or fallback is 128 MiB and the effective limit reaches service and display caches at startup and on change; the separate item and disk choices survive and no total process cap is promised

### Requirement: Private conversation backgrounds
Appearance SHALL offer a checked menu for None (default), Little Garden, Starry Night and Custom image. Switching SHALL repaint only the reading backdrop without moving messages or changing the editor. Images SHALL offer opacity 0–100, blur 0–24 and Fill or Fit entire image. Keep these choices independent of the selected background. Never upload a file or persist its original path.

#### Scenario: Replace or abandon a picture
- **WHEN** a user chooses a local raster file through the supplied desktop picker
- **THEN** app uses the existing local decoder off the graph for a still up to 3072 pixels on its long edge; config stages a private PNG alongside preferences and atomically replaces chat-background.png only for an accepted application/settings ticket
- **AND** cancellation, supersession, visit closure, account loss or failure before acceptance preserves the prior file and selection, removes temporary work and exposes only current failures through localized retryable feedback

#### Scenario: Reopen and adjust
- **WHEN** the selected picture outlives its original file or the private copy cannot be read
- **THEN** runtime restores only the private copy or shows the ordinary reading surface with an error in Appearance; changing fit, blur or opacity never rewrites the picture
- **AND** history keeps decoration noninteractive behind the same list and protects text and selection at full opacity, including empty and status content; a scene without supplied file operations cannot invoke a real picker or read local files

### Requirement: Developer and About workflows
About SHALL provide version, license text, product and contributor links, environment and diagnostic information. Five consecutive Version activations SHALL toggle developer access. Development SHALL group tools, diagnostics including restart and its rendering costs, then media memory. Message properties MUST NOT bypass the active developer policy.

#### Scenario: Consistent gating
- **WHEN** developer access is disabled or revoked while a menu is open
- **THEN** message, reply and status menus cannot expose or execute message properties and no hidden development page remains active

#### Scenario: Existing migration without a replacement
- **WHEN** a release retains the current legacy message-properties migration
- **THEN** a true legacy flag enables developer mode and is consumed as before; an independent toggle or a second required flag is not introduced on its own

#### Scenario: License and diagnostics
- **WHEN** the user views the embedded license, closes it and inspects the effect of diagnostics
- **THEN** focus returns to About, optional rendering overhead and restart are clear before activation and viewing information alone starts no recording
