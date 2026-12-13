# Room operations

## Purpose

Allow room creation and command dispatch to joined bots without confusing historical state with current authority.

## ADDED Requirements

### Requirement: Room-scoped bot commands
The service SHALL recognize validated MSC4391 descriptions from current room state for joined bots only. History and focused pagination MUST NOT replace current state. Commands removed, invalidated, redacted or belonging to a departed bot SHALL cease to be offered.

#### Scenario: Old state arrives
- **WHEN** history contains a superseded command or membership event
- **THEN** only the current room state controls available commands

#### Scenario: Command resolution
- **WHEN** a slash command is entered
- **THEN** built-ins take precedence unless the bot is explicitly named, the longest complete matching name wins and ambiguity or invalid arguments produce a typed error instead of a send

### Requirement: Creation of a group room
The service SHALL require a nonblank trimmed name, trim the optional topic, use the requested join preset, keep directory visibility private and request initial encryption only when selected. It SHALL return a confirmed room ID without fabricating synced room state.

#### Scenario: Public joining
- **WHEN** public joining and encryption are requested
- **THEN** the request uses the public join preset and Megolm initial state without listing the room in the public directory

#### Scenario: No confirmation
- **WHEN** creation times out or a success response lacks a room ID
- **THEN** the outcome is reported as uncertain rather than retried as a known rejection

#### Scenario: Rejected creation
- **WHEN** the server explicitly rejects creation with a non-timeout Matrix client error
- **THEN** the caller receives that rejection
