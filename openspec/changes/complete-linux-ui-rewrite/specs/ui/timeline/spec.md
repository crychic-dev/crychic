# Reading conversations

## Purpose

Keep room and thread history readable and controllable while messages, permissions, layout and pending requests change.

## ADDED Requirements

### Requirement: Chronological bubbles
The conversation SHALL align the current sender's bubbles on the right by sender ID and others on the left, preserving chronological keyboard order, group attribution, access to actions and readable wrapping. Structural events and dividers MUST NOT become speech bubbles.

#### Scenario: Names collide and content wraps
- **WHEN** two people share a name and send long code, bidirectional identifiers, emotes, notices, quotes, links, stickers or media
- **THEN** alignment follows identity, group authors are identifiable and readable text, link boundaries, reply targets, reactions, edits, redactions and actions remain available at narrow width

#### Scenario: Group boundaries
- **WHEN** a sender posts within two minutes of the group head, then replies, crosses midnight or reaches an unread divider
- **THEN** compact followers retain attribution, each reply starts a group, and day or unread boundaries break it; more than three consecutive updates collapse into an accessible disclosure without hiding calls

### Requirement: Stable reading across history changes
A visit SHALL restore its saved event and signed offset before the initial unread boundary or end. Prepending, media resizing, locale changes and presentation changes SHALL preserve that real event. Direct scrolling, dragging, selection, typing and composition MUST override conflicting automation.

#### Scenario: Held prepend at zero
- **WHEN** older messages arrive while the top visible event is held at offset zero
- **THEN** the visible order remains steady until release, the same event and offset survive insertion, and late scroll reports cannot start another move

#### Scenario: Confirmation or removal
- **WHEN** an anchor is replaced by a confirmed local echo or removed
- **THEN** only a matching sender and transaction retain the old offset; otherwise use the nearest surviving event, preferring the successor on a tie, at zero offset

#### Scenario: New activity
- **WHEN** a room receives messages during focused history, while held away from the bottom, or at the live end
- **THEN** the first two positions remain still with a reachable new-activity action and only an uninterrupted live-end reader follows automatically

### Requirement: Scoped paging and jumps
Live, focused and thread histories SHALL keep their own progress, boundaries and failures. An explicit event, reply, pin, local date or search jump MUST supersede any earlier movement. No obsolete result SHALL replace a newer view, even before its next redraw.

#### Scenario: Short page and independent failure
- **WHEN** a short focused window approaches both edges and one direction fails
- **THEN** each available direction loads at most once concurrently, the other can finish, and the failed direction requires explicit retry; live and thread history do not request a focused newer page

#### Scenario: Missing anchor or hidden marker
- **WHEN** local hydration cannot satisfy the saved anchor or unread marker
- **THEN** a current context result restores the intended event or correct side of a hidden marker without highlight; failure offers retry at the oldest available region, never a jump to the live end

#### Scenario: Superseded response
- **WHEN** a delayed context or date result arrives after a local match, user input, another jump, return to live, leave and rejoin, or account replacement
- **THEN** it cannot change the active stream, clear a successor's pending state, highlight an event or publish stale room content

#### Scenario: Deliberate jumps
- **WHEN** a user follows a reply or pinned item, picks a calendar date, or requests the live end
- **THEN** local targets require no fetch, edits resolve to the displayed original, a date starts at local midnight with the last earlier result when necessary, and only an accepted explicit jump highlights
- **AND** a failed explicit jump keeps the viewport; a missing thread reply never replaces that thread with main-room history

### Requirement: Reading is not positioning
The client SHALL acknowledge only actual reading of eligible displayed events in the intended visible stream under the current privacy choice. Main-room and thread progress SHALL be separate. The initial unread boundary SHALL stay fixed for a visit and be recomputed on re-entry.

#### Scenario: False reading signals
- **WHEN** a room opens, restores, changes layout, receives a background reply, or appears in preview
- **THEN** positioning or delivery alone produces no receipt or implicit badge clearance; pending items and synthetic headers are never receipt targets

#### Scenario: Thread and collapsed updates
- **WHEN** the user reads a thread or a collapsed update group
- **THEN** the thread root is not an unread reply, thread progress does not advance the room, and a collapsed group uses real events for its first anchor and last eligible progress

### Requirement: Targeted selection and actions
The client SHALL distinguish text selection, multi-message ranges and scrolling. It SHALL support keyboard and pointer access to reply, edit, react, pin, thread, receipts, copy, forward, export, report, deletion and permitted details or source. Every action MUST recheck the original target and current rights.

#### Scenario: Drag origin
- **WHEN** a primary press begins on an eligible row, leaves it and enters another row in selection mode
- **THEN** the range follows direction, reversal and edge scrolling, stops on release and never includes unrelated events from a recycled row

#### Scenario: Non-row press
- **WHEN** a press begins on the scrollbar, sidebar, editor, blank space or an overlay, or a menu interrupts selection
- **THEN** no message drag is armed through dismissal or release and ordinary text selection remains usable

#### Scenario: Confirming a changed target
- **WHEN** a user opens a destructive confirmation and the target becomes unavailable or permission changes
- **THEN** no substitute event is used, no operation is reported as successful and dismissing returns to a valid focus target
