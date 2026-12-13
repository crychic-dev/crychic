# Matrix account and trust Specification

## Purpose

Keep the Matrix service responsible for sign-in, device state and recovery. Apply [T1–T3](../../application/tasks/spec.md), [local protection](../../../changes/sync-upstream-services/specs/matrix/local-protection/spec.md) and [session security](../../../changes/sync-upstream-services/specs/matrix/session-security/spec.md). Those contracts describe service obligations, not proof of desktop integration.

## Requirements

### Requirement: M1. Restore and authenticate one generation

`internal/matrix` SHALL own the pinned gomuks hicli client and protocol operations. `client_session.go` separates local restore from network startup. Do not race the client's version negotiation with capability discovery. Distinguish an empty profile, failed restore, transient network loss and an invalid session. A temporary outage must not become a destructive reset. Do not invent a room selection on restore.

Bind discovery, supported password, browser and device authorization flows to their homeserver and attempt. Respect cancellation, expiry and server retry instructions. Reject a superseded callback and close its resources. Publish a current `SignIn` at the account boundary in `sign_in.go`. A sync refresh is not a new generation. `ui/app` binds the corresponding operations to application tasks; pages never own the protocol client.

#### Scenario: Two homeservers respond out of order

- **WHEN** a user switches server during discovery and the first attempt later completes
- **THEN** only the current server's supported methods and result may be used and no action starts for the previous attempt

### Requirement: M2. Trust, access and recovery are independent

The service SHALL distinguish workspace eligibility, verified device identity, observed transport protection, local storage protection and backup state. A saved sync position, a decrypted message or a reachable workspace proves none of the others. Verification, device management and recovery actions must identify the intended device and current challenge. A mismatch, expiry or cancellation cannot confirm trust.

Follow the linked service rules for protected storage, first-sync gating, stable `m.key_backup` and legacy compatibility. Preserve unrelated account data and report partial writes. Keep backup recovery distinct from allowing new uploads. Do not enable a storage migration merely because an API exists. Require an approved failure and recovery journey before changing the desktop default.

#### Scenario: A restored account has stale backup data

- **WHEN** local state suggests uploads are allowed but the refreshed choice is unavailable or off
- **THEN** new uploads remain paused, existing recovery access is not disabled by that choice and the device is not labeled verified without evidence

### Requirement: M3. End the session before releasing its data

A sign-out SHALL revoke the generation before any replacement can accept work. Stop sync, polling and notifications, drain or invalidate pending writes as appropriate and separate local removal from remote revocation. Never report remote success on a timeout. Prevent residual private state from being exposed or rebound on failure. Limit removal to the intended Pingwink scope under [L1–L3](../../storage/local/spec.md). Ordinary shutdown preserves eligible session data.

#### Scenario: The same account signs in again

- **WHEN** a prior verification, save, recovery, notification or media callback completes
- **THEN** it cannot publish to the replacement, issue another operation for it or restore cleared content
