# Desktop session

## Purpose

Let people open the correct account and return to the intended task without exposing a previous session or losing local data.

## ADDED Requirements

### Requirement: Single owner at launch
The Linux application SHALL restore usable window bounds, route subsequent activations to the primary instance and open only a validated explicit destination. It MUST NOT start a second account or choose a room merely because rooms exist.

#### Scenario: Restored account with no target
- **WHEN** an existing workspace opens without an explicit room
- **THEN** its navigation is usable and the conversation area invites selection without entering or reading any room

#### Scenario: Second launch
- **WHEN** another invocation delivers a supported callback or room target
- **THEN** the existing instance handles it once for the intended session or rejects it without opening unrelated content

### Requirement: Recoverable startup
Startup SHALL keep the window responsive, reveal progress only while still pending after 200 ms, and offer a localized retry or exit on failure. The UI MUST NOT trigger a storage migration by default, replace unreadable data, bind a failed session or downgrade protection on an error.

#### Scenario: Fast and slow opens
- **WHEN** an opening finishes before the delay or remains pending through it
- **THEN** the fast path shows no progress flash and the slow path shows one in-place progress indicator until an outcome replaces it

#### Scenario: Local initialization fails
- **WHEN** a local session cannot open and Retry is activated twice
- **THEN** only one new attempt runs, the original data remains intact and only a current success can show a workspace

#### Scenario: Exit during initialization
- **WHEN** the window closes before the pending attempt finishes
- **THEN** no late completion opens a window or starts synchronization and startup work finishes before its resources are released

### Requirement: Ordered restoration and capability discovery
On restore, `internal/matrix` SHALL leave server capability discovery to the network startup path after the pinned client's startup version check returns. Loading cached rooms MUST NOT concurrently populate its version cache. Fresh sign-in and verification reloads retain capability discovery. The UI SHALL honor a completed verification check even when the device had a saved sync token.

#### Scenario: Delayed version check for a restored account
- **WHEN** the command opens a locally synced account, the version response is held and a supported server subsequently confirms that the device needs verification
- **THEN** local navigation can appear while waiting, capability discovery does not race version negotiation, and the workspace gives way to verification without a room selection or duplicate discovery

### Requirement: Sign-in and verification paths
The client SHALL offer only supported homeserver, password, device authorization, callback, QR, short authentication string and recovery paths. It SHALL distinguish sign-in, sync, device verification and recovery, name the intended device and keep credentials out of diagnostics and notifications.

#### Scenario: Interrupted challenge
- **WHEN** an authorization expires, the user cancels, or a verification comparison fails
- **THEN** the user can return or retry without a false success, and a late callback cannot complete another challenge

#### Scenario: Session replaced
- **WHEN** the user signs out and re-enters with the same account and device
- **THEN** no draft, protected image, pending action, notification target or form completion from the previous sign-in becomes active

### Requirement: Desktop effects and orderly exit
The application SHALL respect notification permission, content visibility, room overrides, mute and invite policy. Tray, badges and activation SHALL follow current account authority. Exit SHALL preserve eligible reading positions and preferences, stop work and retain diagnostics and last-exit reporting without revealing private data.

#### Scenario: Hidden notification content
- **WHEN** a notification arrives with content disabled, its recipient opens it and its invitation has since expired
- **THEN** no private message content is displayed and no stale invite action or unrelated room is opened

#### Scenario: Multiple routes and closure
- **WHEN** a joined room appears through two spaces, is read and the window is closed or reopened from the tray
- **THEN** badge state counts the room once, updates on reading and no duplicate notification subscriptions are created

#### Scenario: Confirmed quit
- **WHEN** the user quits during a save or diagnostic recording
- **THEN** eligible state is flushed before the relevant service closes, recording ends once and a subsequent launch can display and dismiss the applicable exit report
