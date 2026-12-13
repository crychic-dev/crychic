# Lifetime contract Specification

## Purpose

Define A4–A5 for process resources, account data, tasks and mounted controls.

## Requirements

### Requirement: Lifetime contract

Pingwink SHALL satisfy A4–A5 below in implementation and acceptance.

#### Scenario: Lifetime contract in use

- **WHEN** an owner ends during a pending operation
- **THEN** the result cannot update the replacement account, task or scene


## A4. One writer per value

| Lifetime | Writer | Reuse and invalidation |
|---|---|---|
| Process and profile | `cmd/pingwink` | One canonical instance lock; join startup and service work, finish diagnostics and flush before release. Hiding a window is not exit. See H1–H3. |
| Stored preferences | `config.PrefsStore` | Serialize accepted snapshots, preserve unrelated values and retry only current failures. See T5 and L2. |
| Media retention | `matrix.MediaManager` and `cache.Store` for their respective tiers | Bound memory and disk separately. Revoke sign-in access independently of bytes retained or evicted. See F1–F3. |
| Synced account | State under its lock, updated through account-bound services | Expose detached values. Revoke stale visibility, requests and cache entries per R4 and T1. |
| Sign-in | Session and application task owners | Same user ID is not the same sign-in. Cancel all children and invalidate tickets on sign-out. |
| Open form | Editable account fields, not rendered inputs | Seed once. Page changes and resizing retain drafts. Explicit dismissal ends the form, not the sign-in. T2–T3 govern conflicts and stale results. |
| Room and optional thread within a sign-in | Drafts, uploads and reading tasks | Keep selection, reply, edit, dismissal and attachments across visits; paging follows the task, not a rendered row. See T4 and N5. |
| Window | Runtime and workspace | One selected conversation and auxiliary task. Window-local visit path, filter and row position. Persist only explicit accepted choices. Release observers once. |
| Control or mounted cell | nsgo scope | Focus, preedit, hover, press, animation, native event bindings and visible media subscription. Cancel on replacement or disposal. Never commit an IME buffer on behalf of a task. |
| Palette session and preview | Tool owner and separate synthetic sign-in | Keep overrides for this process per C5. Closing a scene cancels only its work, not the live sign-in or shared appearance observer. |

A system widget displays the owner's value; it does not acquire a second edit or persistence lifetime. Apply value and disabled-state updates in place without echoing a command. Ignore late events from a disposed or rebound control, including when a new visit has the same key.

A presentation change is not a new task. Changing the available width, palette, locale or scale must not start another fetch, save, join, receipt or send. A new task or explicit retry may start work. A stale success may update an authorized saved value only under T1–T4; it must never consume newer input, clear another pending operation, dismiss a newer editor or reclaim focus.

## A5. Reflow and scenes

1. Recompute available space when width, insets, language or text metrics change. Never commit or cancel composition to change presentation.
2. Retain the active room, thread, auxiliary task, open form or dialog, focus target, selection and event plus offset. Keep editors mounted. Keep visit history in the window. Revalidate membership, never transfer another sign-in's state.
3. Reflow only affected regions in place. Restore the event or nearest survivor only while input has not superseded that restoration. A temporary constraint never overwrites a preferred width.
4. A preview starts at the same page constructor with local data and local operations, not the live task owners. Share design observations, not real effects. Compare against a normal mount under identical conditions.

Verify both directions, including rapid reversals, composition commit and cancel, explicit closure, lost authority, delayed results and disposal. Use N3–N6, C5–C6 and V2–V5, V7. Never restore by timer, global focus or a saved list index alone.
