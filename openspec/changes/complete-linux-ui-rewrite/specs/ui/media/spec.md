# Media and transfers

## Purpose

Make media useful without leaking hidden content, reusing another person's access or losing an attachment during navigation.

## ADDED Requirements

### Requirement: Authorized display
A cell SHALL display only content currently permitted for its account, room, event and visibility. Protected descriptors and cached pixels MUST NOT authorize a fetch. Hidden previews and disallowed invitation portraits SHALL remain neutral until policy or a permitted explicit action allows disclosure.

#### Scenario: Reveal one item
- **WHEN** the user explicitly reveals a hidden event and restarts the same session
- **THEN** only that event's choice is retained, no other event sharing its image is revealed and signing out removes the account's local reveal state

#### Scenario: Permission or row changes
- **WHEN** a request finishes after scrolling away, row reuse, sign-out, a membership change or loss of permission
- **THEN** it cannot paint the old asset, initiate a follow-up for the new identity or expose its private source in an error

#### Scenario: Animated content under pressure
- **WHEN** several stickers animate while the user scrolls away, returns and resizes under a small memory limit
- **THEN** visible items redraw correctly without stale frames or another row's image, and offscreen retention remains bounded apart from explicitly held work

### Requirement: Destination-bound attachments
Picking, dropping or pasting files and images SHALL create one transfer per intended attachment bound to the originating draft. Transfers SHALL expose readiness, progress, editing where supported, retry, cancellation and removal without blocking text entry.

#### Scenario: Thread upload during reflow
- **WHEN** an upload starts in a thread and the user changes window width or types in the room
- **THEN** completion belongs solely to the thread, readiness enables only the matching send and a canceled or replaced file cannot reappear

#### Scenario: Edit before submission
- **WHEN** an attachment is edited or replaced while preparation is pending
- **THEN** only the current output is eligible for submission and retry retains the intended destination and encryption policy

### Requirement: Retrieval and inspection
Authorized files, images and video SHALL provide the applicable download, progress, cancel, retry, copy, save, zoom, pan, rotate, edit, playback and sender navigation actions. Errors MUST preserve privacy and dismissal SHALL return to the initiating task.

#### Scenario: Viewer interruption
- **WHEN** an image or video is closed during load or playback
- **THEN** playback and view-only work stop, focus returns without moving the history and no late result can reopen the viewer

#### Scenario: Failed download
- **WHEN** retrieval fails or the user cancels
- **THEN** the download surface distinguishes failure from cancellation, never presents a partial result as complete and permits an authorized retry after failure

### Requirement: Public pictures stay separate
Public About pictures SHALL load lazily under the public image policy without sending account credentials. Unavailable images SHALL have a fallback and a bounded retry path.

#### Scenario: Reopen after failure
- **WHEN** a public portrait fails and the page is dismissed and reopened
- **THEN** the owner cannot be updated after dismissal, immediate retries respect backoff and repeated visible requests can reuse a valid public result without consulting a private cache
