# Local data and storage Specification

## Purpose

Distinguish user data from rebuildable data before opening, migrating, evicting or deleting anything. Paths and ownership follow [H1](../../runtime/desktop/spec.md), [E2–E5](../../architecture/conventions/spec.md) and [M1–M3](../../matrix/session/spec.md).

## Requirements

### Requirement: L1. Protect the profile boundary

`config.ResolveDirs` SHALL resolve only Pingwink-owned directories for `moe.ity.pingwink`. A hosting, package or binary rename does not authorize a new profile, probe or import. On first use open signed out. A nonempty but unreadable profile is not first use. Preserve existing files and offer recovery rather than silently creating replacement data.

| Data | Sole responsibility | Not a valid cleanup target for |
|---|---|---|
| Account, crypto state, event history, reading positions | Matrix service and pinned client stores | Media eviction, settings reset or ordinary quit |
| Preferences and selected private background | `config`, coordinated by [T5](../../application/tasks/spec.md) | Timeline eviction, search rebuild or cache clear |
| Derived search tables and triggers | `matrix/search.go` | Unrelated migrations or renderer changes |
| Cached media and managed files | `cache.Store` and [F1–F3](../../media/transfers/spec.md) | Deleting originals, exported downloads or active user selections |
| Log segments, reports and recordings | [H3](../../runtime/desktop/spec.md) | Account recovery or asset packaging |

#### Scenario: Independent first launch

- **WHEN** isolated fixtures contain another client's data and no Pingwink profile
- **THEN** Pingwink opens signed out with no access to the other directories, including discovery reads

### Requirement: L2. Persist accepted values without collateral writes

`config` SHALL distinguish missing, invalid and unreadable input. Normalize only defined fields under their contracts. Serialize atomic snapshots with explicit failure and retry per T5. Preserve explicit false, zero and other valid choices. Never overwrite an unreadable file with defaults. An asynchronous picker or save from a superseded visit cannot replace a later selection. A failed background replacement must preserve the previous usable copy and the original user file.

#### Scenario: A save fails during another edit

- **WHEN** the user changes an unrelated field before retry
- **THEN** the latest accepted snapshot is persisted once without replaying the first edit and survives restart

### Requirement: L3. Treat derived state as rebuildable, not authoritative

The Matrix service SHALL own its schema integration. Respect hicli account and crypto upgrades before dependent operations. Version Pingwink-owned indexes, register required SQLite functions on applicable connections and restore dependent triggers after relevant table changes. Preserve event data, CJK search behavior, access checks and account isolation. A rebuild must not reintroduce old redacted text. Never fix an upgrade failure by deleting the profile.

For each migration identify the previous and target formats, data owner, interruption behavior, recovery or rollback limitations and fixtures for existing and fresh profiles. Validate re-entry after interruption and a second open without repeating a completed migration. Do not assume older releases can read changed data.

#### Scenario: A dependency rebuilds the event table

- **WHEN** a pre-upgrade database with multilingual messages is reopened and an event is edited or withdrawn
- **THEN** the new index reflects the current eligible content without duplicated rows, lost account data or stale matches
