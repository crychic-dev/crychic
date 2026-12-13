# Palette editor and real scenes

## Purpose

Let developers inspect and change specific visual targets while interacting with real application pages in a safe synthetic session.

## ADDED Requirements

### Requirement: Edit by meaning
The palette tool SHALL identify each editable component, part and applicable state by stable ID, localized name, actual usage and default origin. Equal colors MUST NOT imply shared edits. A shared change SHALL list affected inheritors first and preserve explicit overrides.

#### Scenario: Selected room background
- **WHEN** a user overrides the selected room row background
- **THEN** the corresponding visible rows change in both live and preview views, while unselected rows, menu selection, entry selection, unread ink, focus and unrelated parts remain unchanged

#### Scenario: Inheriting a shared value
- **WHEN** an author changes a shared default, resets an explicit exception, then resets the current palette
- **THEN** initially only listed inheritors change, the exception then inherits the new value, and the palette reset clears only the current set of overrides

#### Scenario: Transparent or unreadable edit
- **WHEN** the user sets any alpha byte including zero or chooses an unreadable pair
- **THEN** a checkerboard exposes transparency, the raw RGBA value round-trips through copy and export and a contrast warning does not silently change a second paint

### Requirement: Tool lifetime
Developer settings and Ctrl+Shift+Y SHALL address a single tool per owner window. Draft overrides SHALL survive closing and reopening within the process, keyed by design, polarity, source and explicit parameters, not transient samples or window geometry. Quitting MUST discard them.

#### Scenario: Another source or a late callback
- **WHEN** the desktop accent changes, the user switches source and back, or an old tool callback fires after reopening
- **THEN** the matching edits survive, other choices are untouched and a disposed tool cannot modify the current one

### Requirement: Production scene parity
The tool SHALL present the actual room browser, timeline, editor, settings, menus and dialogs with synthetic data. Current design, workspace geometry, locale, scaling, backdrop and motion SHALL match the owner unless explicitly simulated. A desktop scene MUST NOT collapse merely because the inspector takes space.

#### Scenario: Equal inputs
- **WHEN** the same synthetic page is opened normally and in preview at the same viewport with time, animations, fonts and content held equal
- **THEN** control structure, geometry, state and final pixels match exactly inside the content boundary, including after interacting with a menu or editor

#### Scenario: Inspect versus interact
- **WHEN** a user hovers, focuses, types, opens a dialog, triggers a local error or switches to target inspection
- **THEN** interactive mode exercises actual controls, inspection identifies the real target without invoking it and simulated differences are labeled

### Requirement: No external scene effects
Preview SHALL be isolated from real sign-ins, messages, preferences, files, notifications, network and desktop operations. Missing simulated actions MUST NOT fall through to live handlers. Only explicit inspector commands outside the scene can copy or export edits.

#### Scenario: Dangerous actions and disposal
- **WHEN** a scene requests send, join, reveal, upload, an external link, paste, clipboard write, settings save, notification, another inspector or a public portrait
- **THEN** only local synthetic results or an unavailable state are observable, no real data or external effect is reached and closing the scene does not cancel live tasks or duplicate desktop listeners
