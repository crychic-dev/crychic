# Composing messages

## Purpose

Keep text, selection, attachments and delivery tied to the room or thread where the user started the draft.

## ADDED Requirements

### Requirement: One draft per destination
Each sign-in SHALL retain independent drafts for the room and each thread. Visits through other spaces, jumps and layout changes MUST NOT create another draft. Text, UTF-16 selection endpoints, reply or edit target, pending attachments and dismissed previews SHALL survive a return.

#### Scenario: Leave and return
- **WHEN** the user selects text across an emoji, replies in a thread, edits the room draft and returns to the thread
- **THEN** each draft retains its own contents, selection extent and actions; changing account clears the prior owner's drafts

#### Scenario: Target control
- **WHEN** a long reply or edit target appears with large text
- **THEN** the clickable target stays within two lines with a full accessible name, a separate one-line reply snippet where available and an independent cancel action; cancel reply keeps text and cancel edit clears its edit text

### Requirement: Native editing and shortcut ownership
The active editor SHALL support formatted Enter, unformatted Ctrl+Enter, native multiline Shift/Alt+Enter, native text paste, Page Up/Down including repeat and Escape for the innermost interaction. It MUST NOT take input from an active composition, suggestion, dialog or another field.

#### Scenario: Preedit during delivery
- **WHEN** an earlier send succeeds during composition
- **THEN** the composing buffer is not replaced or submitted; commit retains new input, while cancellation without edits permits clearing only the submitted revision

#### Scenario: Edit previous
- **WHEN** Up is pressed in a focused empty editor with no composition, suggestion, reply, edit or attachment
- **THEN** only the newest confirmed editable own text from the live room or exact active thread is offered with caret at end, excluding the thread root and unrelated focused history

#### Scenario: Line and page growth
- **WHEN** the user types trailing newlines or repeatedly pages from the editor
- **THEN** the field grows in measured line steps through eight lines before internal scrolling, and each eligible page key moves the intended history by 90 percent of its viewport

### Requirement: Revision-safe delivery
Submission SHALL capture the destination, content, formatting, relation and ready attachments once. It MUST reject duplicates, invalid edits, blank text without files, unfinished uploads and lost posting rights. The field SHALL remain editable and a result MUST NOT consume newer input.

#### Scenario: Delivery outlives the field
- **WHEN** A is submitted, the user types B or edits back to A and leaves the page before success
- **THEN** the submitted draft alone was sent once and only an unchanged submitted revision can be cleared on return

#### Scenario: Failed operation
- **WHEN** a send, edit or attachment operation fails or rights change
- **THEN** current unsent work remains editable with a localized outcome and applicable retry, removal or cancel action; no retry can silently duplicate completed parts

### Requirement: Suggestions and commands
Suggestions SHALL support mentions, recent emoji, stickers, pack search and built-in and current joined-bot commands for the intended room. Matching built-ins SHALL precede equivalent bot matches unless explicitly addressed. An insertion MUST be distinguishable from sending.

#### Scenario: Ambiguous command
- **WHEN** command names or aliases overlap, or a required argument is invalid
- **THEN** the user can choose an unambiguous insertion, receives localized usage or ambiguity on invalid submission and no unintended message is sent

#### Scenario: Command disappears
- **WHEN** a bot leaves or its command is removed while suggestions are open
- **THEN** old history cannot reintroduce the suggestion and submission rechecks the room, longest complete match and reply or thread target

#### Scenario: Picker navigation
- **WHEN** the user scrolls a large sticker pack, filters results, chooses a recent emoji or dismisses suggestions
- **THEN** the visible item acts on the correct draft, pending composition keeps its keys, and closing returns focus without an extra send

### Requirement: Link preview consent
Outgoing previews SHALL follow account, room and encryption policy at lookup and send. A dismissal MUST persist with that draft and a late response MUST NOT revive a dismissed or changed link.

#### Scenario: Policy revoked during lookup
- **WHEN** the link is removed, dismissed or no longer permitted before a response arrives
- **THEN** neither the card nor its metadata is attached to the outgoing message
