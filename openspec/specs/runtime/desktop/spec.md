# Desktop process and platform effects Specification

## Purpose

Define process ownership independently of the page tree. Apply the [desktop scenarios](../../../changes/complete-linux-ui-rewrite/specs/ui/desktop-session/spec.md) for visible Linux behavior and [A4–A5](../../architecture/lifecycle/spec.md) for cancellation.

## Requirements

### Requirement: H1. One owner from launch to exit

`cmd/pingwink/main.go` SHALL resolve Pingwink directories from the application ID, use the canonical data directory for instance identity and secure exclusive ownership through `internal/instance` before opening mutable account or cache stores. Use nsgo handoff where available. A duplicate may deliver a supported activation once or exit; it MUST NOT start sync, open the account database or flush stale preferences. An arbitration error is not permission to proceed.

`startup.go` owns the opening attempt and resources. Bind preferences, cache, state and Matrix once; complete local loading before publishing a ready connection. Start network activity only for the current attempt. `ui/app.Window.Root` owns progress, error, retry and quit, not the database. No retry overlaps an earlier attempt. Closing cancels startup, joins workers, drains accepted service writes before database closure, closes the cache after its consumers, flushes eligible settings, finishes diagnostics and releases instance ownership. Do not confuse hiding to tray, quitting and signing out.

#### Scenario: A second launch and an interrupted restore

- **WHEN** a second process addresses the same directory through a path alias while the primary is restoring and the primary then quits
- **THEN** at most one mutable service opens, no late result starts sync, resources close once and a later launch can acquire ownership without losing the saved sign-in

### Requirement: H2. Platform effects are scoped to the intended recipient

The app SHALL bind OS actions at the window boundary. Keep notification eligibility in [M7](../../matrix/sync/spec.md), device choices in `config`, delivery in the host binding, and activation routing in the current workspace. Recheck permission, sign-in, visibility and destination on delivery and activation. A denied or unsupported effect cannot imply success, expose private fallback content or change read state. Badges count distinct eligible rooms, not navigation paths.

Tray actions, pickers, external links, sharing and clipboard operations require their intended context. Cancel or discard obsolete results. Do not subscribe twice on remount, mutate the desktop, or install live handlers in a preview. Keep host calls on the required queue and marshal results back without blocking either side.

#### Scenario: A stale notification survives sign-out

- **WHEN** its action arrives after the account, invitation or membership changed
- **THEN** no content is disclosed and no unrelated room opens, even if a new sign-in has the same user ID

### Requirement: H3. Diagnostics belong to this installation

`applog`, `profiling` and `uiprof` SHALL separate bounded normal logs, previous-exit reports and explicitly requested diagnostic recordings. Scope a next-launch request to one launch. Limit retained files and report sizes. Finish recordings once, including on orderly signal exit. An unavailable recorder must not block normal operation. Never collect another application's reports or acknowledge a report that failed to load.

Keep credentials, recovery material, message bodies, drafts and private attachment content out of diagnostics. Do not send a report automatically. Exports require a deliberate user action, only selected Pingwink data and a visible result. Treat captures and profiles as private, never as repository inputs.

#### Scenario: A diagnostic session ends

- **WHEN** a diagnostic launch exits during recording and a normal launch follows
- **THEN** the recording ends once, ordinary startup does not restart it, and inspecting or dismissing the previous exit causes no network submission
