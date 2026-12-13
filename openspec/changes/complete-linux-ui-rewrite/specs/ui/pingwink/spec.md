# Pingwink

## Purpose

Deliver an independent client with one workspace. This approved delta supersedes the split/combined contracts (N1–N5), duplicate client package requirements (A1–A5), earlier presentation and preference counts (S1–S9), preset sources (C1–C3), visual style and blur restrictions (D1–D5) and corresponding V1–V7 matrix dimensions. Run each applicable behavior assertion in wide and compact geometry instead of each retired client. No unrelated behavior, safety, input or contrast requirement changes.

## ADDED Requirements

### Requirement: Independent identity
Pingwink SHALL use pingwink for its Go module, command and artifacts, moe.ity.pingwink as stable application ID, and https://github.com/cuskiy/pingwink as repository. It MUST NOT inspect, import, migrate, modify or delete Crychic data, credentials or settings. Desktop, tray, packages and README SHALL use the neutral penguin. True attribution and upstream records MUST remain intact.

#### Scenario: Parallel installations
- **WHEN** a new Pingwink profile starts beside another client's account
- **THEN** it starts signed out with independent preferences, databases, cache, logs and instance arbitration; repository moves never change storage identity

### Requirement: One responsive workspace
A single room browser SHALL use horizontal space tabs and one search entry. Compact width SHALL show one pane with Back; sufficient width SHALL show browser and conversation together. Messages SHALL use sender-aligned bubbles. Reflow and live preference updates MUST NOT remount the active editor or reset selection, preedit, draft, focus, reading anchor or form state.

#### Scenario: Change width during input
- **WHEN** the window crosses the width threshold with an active room or Settings visit
- **THEN** the same task and editor survive without extra requests, sends or receipts and Back restores the previous destination

### Requirement: Local search
For this cutover the unified search SHALL cover joined rooms, direct contacts and recent locally available messages. It MUST NOT query a directory, join a room or expose redacted or undecryptable content. Remote search and directory pagination from the earlier workspace plan remain outside P5.

#### Scenario: Search from a conversation
- **WHEN** Ctrl+K is pressed outside composition and modal interaction at either width
- **THEN** the same search field receives focus; Up and Down navigate matching rooms and Enter opens the selected room at its latest matching local message when applicable
- **AND** Escape cancels search and restores the originating conversation, focus, draft, selection and reading position without sending a message or interrupting composition

### Requirement: Material surfaces and appearance
The client SHALL use grouped rounded surfaces, unboxed monochrome icons, clear type hierarchy and desktop keyboard semantics. Appearance SHALL expose exactly mode, color, chat background, blur, animation and language, live and durable. Automatic and manual seeds SHALL use the same Neutral SPEC_2025 resolver for surfaces, foregrounds, messages, actions and states. There MUST NOT be a layout picker, presets, style or algorithm choices.

#### Scenario: Seed and language change
- **WHEN** a user selects any RGB color, changes polarity and language, restarts, then returns to automatic
- **THEN** the explicit seed survives until automatic is selected; the latest desktop accent, toolkit value or deterministic fallback applies and follows recovery independently of polarity

### Requirement: Independent effects
The application SHALL sample the actual backdrop within bounded bubbles, menus, dialogs and applicable floating panels with a shared blur preset and sharp foregrounds. Turning it off or requesting reduced transparency SHALL stop this sampling independently of image processing. Disabling animation or requesting reduced motion SHALL immediately settle transitions without moving targets.

#### Scenario: Effect combinations
- **WHEN** the four combinations are exercised with a high-frequency picture behind the controls
- **THEN** only enabled backdrops soften the underlying pattern, foregrounds remain legible, disabled effects do no rendering work and input stays responsive
