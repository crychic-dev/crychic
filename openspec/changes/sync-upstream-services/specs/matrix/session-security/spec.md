# Session security

## Purpose

Report observed session security separately from workspace access and honor the shared key backup choice.

## ADDED Requirements

### Requirement: Trust evidence
The service SHALL distinguish verified device identity from the ability to open a workspace and report homeserver transport security only for the observed origin.

#### Scenario: Restore existing session
- **WHEN** local data permits workspace access without confirmed device signatures
- **THEN** the current device is not represented as verified solely because the session opened

#### Scenario: Connection changes
- **WHEN** a different HTTPS origin is queried without a matching verified observation
- **THEN** the status is unconfirmed rather than inheriting another origin's result

#### Scenario: HTTP connection
- **WHEN** the homeserver URL uses HTTP
- **THEN** it is identified as plain HTTP

### Requirement: Account backup preference
The service SHALL prefer a boolean stable choice over the inverse legacy flag, treat absent or malformed values as unset, write both representations while preserving other fields, and report partial failures.

#### Scenario: Conflicting choices
- **WHEN** the stable choice disables backup but the legacy flag allows it
- **THEN** the resolved account choice is off

#### Scenario: Write failure
- **WHEN** one event write fails
- **THEN** the error is reported and only successful event writes update local preference facts

#### Scenario: Session replaced during a preference write
- **WHEN** the originating sign-in ends before a read or write completes, even if the user and device reappear
- **THEN** the old operation MUST NOT issue subsequent writes or publish a result to the replacement session

### Requirement: First sync upload gate
The service SHALL pause room key uploads through startup until a successful sync and preference read. Disabling uploads MUST NOT disable access to an existing backup for recovery.

#### Scenario: Offline change
- **WHEN** the first successfully refreshed choice is off
- **THEN** uploads remain paused even if the previous local choice allowed them

#### Scenario: Initial choice unavailable
- **WHEN** the refreshed preference cannot yet be read
- **THEN** uploads stay paused until a successful read after sync, then start only if the resolved choice is not off
