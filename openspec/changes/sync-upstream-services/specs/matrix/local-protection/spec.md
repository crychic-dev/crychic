# Local protection

## Purpose

Preserve local session access and protect persisted credentials when the caller supplies system storage.

## ADDED Requirements

### Requirement: Preserve existing local keys
The service SHALL accept a 32-byte key or its 64-digit hexadecimal representation, reject unreadable or malformed existing keys and never overwrite an existing key during creation.

#### Scenario: Existing key cannot be read
- **WHEN** reading a legacy key fails for a reason other than absence
- **THEN** initialization fails without writing a replacement

#### Scenario: Concurrent first use
- **WHEN** two initializations create a legacy key for the same directory
- **THEN** both use the same complete published key

### Requirement: Optional profile-scoped system protection
The service SHALL isolate system storage by persistent profile ID, migrate a valid legacy key only after successful storage and encrypt persisted account tokens when protection is enabled. It SHALL NOT silently fall back to an unprotected profile on storage failure.

#### Scenario: Protected upgrade
- **WHEN** an existing unprotected session opens with working system storage
- **THEN** the legacy key is preserved in system storage, the migrated local key file is removed and tokens remain protected after refresh and restart

#### Scenario: Inconsistent profile
- **WHEN** protected and local keys disagree or existing nonempty data has no recoverable key under the protected workflow
- **THEN** initialization fails rather than replacing a key or deleting the conflicting file

#### Scenario: Existing desktop caller
- **WHEN** a caller supplies no system storage
- **THEN** a legacy profile still opens without system migration and the service does not claim protection
