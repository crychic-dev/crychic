# Room membership and administration

## Purpose

Ensure each room action has an explicit target, current authority and an honest outcome at all widths.

## ADDED Requirements

### Requirement: Authorized discovery
Space entries SHALL distinguish joined rooms, invitations and permitted unjoined summaries. Expanding discovery SHALL expose only valid direct children of that parent and distinguish loading, empty, denial and retryable failure. Looking at a summary MUST NOT join, read or expose room history.

#### Scenario: Incomplete hierarchy
- **WHEN** a later page fails, repeats a token or loses its parent
- **THEN** a partial result is not shown as success, a revoked route is unavailable and failure does not trigger a retry loop

#### Scenario: Overlapping parents
- **WHEN** a child appears through A and B and A loses the edge with its summary open
- **THEN** A's action cannot use B's routing, and B retains only what B currently authorizes

### Requirement: Explicit membership
Room surfaces SHALL offer address lookup, directory and invitation preview, explicit join, accept, decline and blocking of the actual inviter. Opening a joined conversation SHALL require current membership, not merely a link, invitation or successful request.

#### Scenario: Replacement invitation
- **WHEN** an invitation is replaced by one for the same room with a different inviter or invitation time
- **THEN** the old actions cannot accept, decline or block against the replacement and an absent inviter cannot be blocked

#### Scenario: Join awaiting sync
- **WHEN** an authorized join responds before membership is visible
- **THEN** the client reports the pending transition without fabricating a joined room or fetching private history

### Requirement: Group creation
The room browser SHALL offer group creation with a trimmed required name, optional trimmed topic, private joining and encryption initially selected. Changing join access MUST NOT imply directory publication. The user MUST be able to distinguish a confirmed result, rejection and an uncertain outcome.

#### Scenario: Public joining
- **WHEN** a user chooses public joining and submits twice while awaiting a result
- **THEN** one request uses the explicit encryption choice, keeps directory visibility private and enables Open only after the confirmed room ID is joined locally

#### Scenario: Uncertain result
- **WHEN** creation times out or has no confirmed identifier
- **THEN** the user sees that creation might have succeeded, retains the entered values and is not automatically retried or sent to a fabricated room

### Requirement: Membership and management actions
Room and space details SHALL identify the correct target and expose authorized settings, aliases, parent relationships, notifications, join rules, directory visibility, permissions, state source, upgrades and leave. Member and banned lists SHALL support permitted invite, kick, ban, unban, report, ignore and identity or server details.

#### Scenario: Rights change
- **WHEN** the user's power changes between opening an editor or confirmation and accepting it
- **THEN** the action rechecks the specific room and member, declines a disallowed operation and preserves recoverable edits without reporting success

#### Scenario: Leave and notices
- **WHEN** the user confirms leaving a normal room, or views a server notice
- **THEN** a confirmed departure revokes that room's pages and outstanding affordances while leaving unrelated visits intact, and a server notice offers no Leave

#### Scenario: Room row operations
- **WHEN** a user toggles favourite, low priority, mute or read state, or copies an address or ID
- **THEN** the original authorized target is used, local projections reflect the confirmed result and a failed mutation is not displayed as committed
