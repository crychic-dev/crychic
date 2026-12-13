# Workspace navigation

## Purpose

Give the same signed-in person one adaptive way to navigate Matrix while preserving the conversation and unfinished tasks.

## ADDED Requirements

### Requirement: One browser
The workspace SHALL open on the deduplicated joined-room list including direct rooms. Horizontal tabs expose Spaces and unified search has one entry. Navigation MUST NOT change membership.

#### Scenario: Open a Space
- **WHEN** the user follows a joined Space and returns
- **THEN** the previous visit remains reachable, only actual child links count as hierarchy and a room reached by two paths retains one task

#### Scenario: Room activity
- **WHEN** typing starts and stops in a room with a draft
- **THEN** the row shows typing, then the draft, then saved activity if the draft clears; neither changes activity order, and mute, favourite, mention and unread cues remain distinguishable

### Requirement: Independent scope visits
The workspace SHALL retain its scope, options and visible row plus offset. A space SHALL expose direct rooms and subspaces, not a flattened descendant tree. Direct chats SHALL use the account's direct-room facts, not member count. A scope change MUST NOT reset a joined conversation.

#### Scenario: Shared and cyclic links
- **GIVEN** A links to direct room R and space C, B links to R, C links to S and A, and T is unlinked
- **WHEN** the user visits A, enters C, goes back and opens R through B
- **THEN** A shows R and C but not S, C offers S without looping to A, Back restores A's position, and R shares its draft and unread state across paths
- **AND** All includes R, S and T once each and Direct includes R but not notices

#### Scenario: A path disappears
- **WHEN** the current edge is removed or the selected space becomes inaccessible
- **THEN** the affected visit returns to a valid ancestor or All, retaining other valid paths and the still-joined room, including access to spaces in rootless cycles

#### Scenario: Separate actions
- **WHEN** a user opens a row menu by secondary click, its button or Shift+F10, then that row is recycled or the visit ends
- **THEN** the menu can no longer act on any replacement target; opening a row or its portrait never triggers empty-space dismissal

### Requirement: Search returns to its origin
The browser SHALL offer one visible local search entry and Ctrl+K for joined rooms, direct contacts and recent messages as specified in the [Pingwink delta](../pingwink/spec.md). The full rewrite also requires distinct address lookup and directory results, retained network and server choice and pagination. These remote operations are outside P5. Search SHALL not join a room or take focus from composition.

#### Scenario: Changed query and Back
- **WHEN** the user changes a query before its older page arrives and then closes search
- **THEN** a late result cannot replace the newer list and Back restores the originating visit, position and focus

### Requirement: Safe reflow
A geometry, language or paint change SHALL preserve the selected room, thread, reading anchor, selection, dialog, form, reply, editor and focus. It MUST NOT send, join, publish, acknowledge or reload a task.

#### Scenario: Resize while composing
- **WHEN** a user resizes while an editor has uncommitted composition
- **THEN** the editor remains mounted, composition can commit once, and newer reader motion overrides restoration

### Requirement: Responsive navigation
Width, insets, preferred dividers and text size SHALL determine which panes fit. A temporary clamp MUST NOT overwrite saved sizes. Compact navigation SHALL retain the active task, its return path and access to all scopes.

#### Scenario: Reflow across both collapse thresholds
- **WHEN** the user narrows a wide window while reading details or editing settings, scales text up and down and restores width
- **THEN** optional panes give way before the room list, the most recently used task remains reachable in front, and an explicitly dismissed panel stays closed

#### Scenario: Explicit resize
- **WHEN** a user drags a divider, adjusts it by keyboard or resets it by double activation
- **THEN** the visible result follows the action and only a completed explicit change persists
