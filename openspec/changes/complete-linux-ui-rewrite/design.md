# Design

## Pingwink cutover

The approved [product delta](specs/ui/pingwink/spec.md) and P1–P10 in [tasks](tasks.md) supersede the earlier dual-client and palette plan below. One retained workspace replaces client handoff. One Material 3 resolver feeds desktop controls. A new application identity starts with separate storage, not an upgrade of Crychic. Earlier decisions remain historical context; no earlier green run accepts the new paths.

## Context

Implementation decision: see [source reconciliation and owner review](decisions.md). See [motivation and scope](proposal.md), the [SDD index](../../specs/README.md), [rewrite guide](../../ui-rewrite.md) and [upstream ledger](../sync-upstream-services/ui-handoff.md). The guide's “用户要求” is relevant input, **not** a verified replacement for the requested `user.md`. No file by that name was located in the checkout or its visible Git history. Confirm the source and reconcile any differing requirements before treating this plan as approved. Do not infer approval from a previous run, a passing test or OpenSpec file status.

The reference is the dirty `sy-colors` working tree, not HEAD `88903be`. The separate service change through `7c96ac5` is complete in that tree; its [verification](../sync-upstream-services/verification.md) is neither an original rewrite baseline nor native acceptance. The permanent OpenSpec contracts now define the shared baseline. The four upstream service specifications are inputs, not deltas to rewrite here.

| Historical observations before reset | Consequence for the continuation |
| --- | --- |
| `cmd/crychic/main.go:191–223` constructs the old App and opens the service before installing its view. `internal/ui/app.go:460,822` still constructs the former screens. There are 112 non-test and 75 test Go files directly under `internal/ui`. | Preserve the entry responsibilities and inventory assertions, not the old renderer, broad `chatHost`, page state or file count as a deletion rule. Inspect UI responsibilities outside this directory too. |
| `ui/runtime/workspace.go` takes reading and auxiliary nodes; `browser_test.go` supplies text and action logs. `features/history/list_test.go` and `runtime/composer_test.go` exercise real pieces separately. | Keep verified behavior under review. A row fixture is not a working conversation, and application field tests are not mounted form tests. |
| `runtime/navigation.go:99` saves a choice directly. `config/prefs_store.go:88` updates memory and schedules an asynchronous write. | Validate the incoming presentation before publishing the choice; distinguish rejection from a later disk error. |
| `application/timeline/lookup.go` expects a conditional install. `matrix/focused.go:147–258` clears or installs focus, updates caches and notifies before returning. `jump_date.go` also calls that path. | Checking a request ID only after these functions return is too late. Separate preparation from publication. |
| `ui/account_settings.go:335–346,378–397` resets all fields on name edit/cancel and replaces newer typing after status success. `ui/palette_preview.go` builds independent pages. | Replace those paths, not their symptoms. Test the shipped form and the exact production constructors in isolation. |
| `config/config.go:449` consumes the old properties flag; `ui/settings_development.go` offers 100 MiB rather than 128. `ui/components/avatar` depends on Matrix media types. | Address compatibility and isolate display values at the edge; do not infer that dependency updates completed any page. |

Paths below omit `internal/` unless stated otherwise. “Current” paths locate existing seams; new paths and API names are proposals, not claims they already exist.

## Goals / Non-Goals

**Goals:** Keep the approved data, behavior and verification contracts. Establish one executable path from launch through the responsive workspace, with one writer per value and explicit failure, cancellation and test boundaries. Make a complete room visit the first integration proof. Make changes to one presentation, control family, service or paint independently reviewable.

**Non-Goals:** Replaying the upstream diff; a new protocol client, reactive framework, theme engine, runtime registry or second design language; a compatibility shell; reimplementing the Windows graphics backend; real account operations; new dependencies, lock changes or unilateral data migration. Material, an independently designed Classic, multi-language packaging and Web remain future boundaries from E5.

## Decisions

### 1. Establish the owner map before moving code

[Architecture A1–A5](../../specs/architecture/overview/spec.md), [package owners A2](../../specs/architecture/packages/spec.md), [dependencies A3](../../specs/architecture/dependencies/spec.md), [lifetimes](../../specs/architecture/lifecycle/spec.md), [E1–E6](../../specs/architecture/conventions/spec.md). This revises the former A2/E2 entry at `ui` and the shallower client and feature paths. Keep N1–N5/T4, S1–S9 and V7 aligned with the package map before each move. Keep the executable, data formats and startup semantics stable; change the internal Go import in its real consumer, not via a forwarding package.

Use responsibility first, feature second. Within the UI tree a category has only subdirectories. A leaf contains one Go package with its adjacent tests; no mixed parent implementations. This is a project choice, not a Go requirement. Create a leaf with its first real caller and tests, never as scaffolding.

```text
cmd/pingwink                    executable, instance and shutdown
internal/
  state   matrix   config   locales   appearance      existing owners
  application/{session,account,rooms,timeline,composer,media,search,settings}
  platform/{desktop,notifications}
  ui/
    app                         production entry, service and effect adapters
    runtime                     window, scoped bindings and reflow
    client/
      workspace, settings       space tabs, search, recent rooms and preferences
    layouts/panes               shared bounds and divider geometry only
    features/
      account/{signin,verification,profile}
      rooms/{browser,search,details,members,moderation}
      chat/{history,compose,selection}
      media/{transfers,viewer}
      settings/{appearance,privacy,devices,storage,server,development,about}
    components/{avatar,richtext,attachments,reactions,emoji}
    design/gtk
    foundation/{color,typography,icons,motion}
    developer/{palette,inspector,preview}
```

- The list is an ownership map, not a quota. Keep related files together unless the consumer, invariants and tests justify separation. For example, put the tabs, search and visit choices in client/workspace; no separate packages for each header, option or icon. A feature such as notifications belongs with its actual settings surface and task, not in a generic package. Keep GTK controls in one cohesive leaf. Move the existing new browser, history and editor only after reviewing their contracts, not by recategorizing old renderers.
- `app` supplies actual operations and desktop services to runtime. Runtime composes the workspace and settings with shared history and composer, using features → components → GTK → foundation. Layouts take sizes and children, never client IDs or Matrix state. Extract `layouts/panes` only with a real second layout caller; until then the existing allocator stays in runtime. No sibling imports, upward imports from features or design, or imports of developer fixtures from normal pages. The app passes the normal page constructor to the tool.
- Each task consumes data and the few operations it actually needs. No nsgo, UI, appearance listeners, concrete Matrix types or parent session import in leaf application tasks. No shared mutable service bag. At the app edge project `avatar.Cache`'s current Matrix values to a consumer-owned permitted picture request and immutable result; no protocol client or encrypted descriptor in a component. Do not rewrite unrelated Matrix internals to change a dependency report.
- Prefer ordinary functions, structs, typed callbacks and consumer-defined small interfaces. A flat package allows unintended access to every field; duplicating whole trees creates two implementations of every rule. This map allows divergent routes and visual structure with shared semantics. If two callers differ in activation, lifetime or focus behavior, keep their composition separate instead of adding style switches to a common control.

### 2. Bind work to the actual sign-in, not to the page

[T1–T5](../../specs/application/tasks/spec.md), [S1–S9](../../specs/features/surfaces/spec.md), [desktop session](specs/ui/desktop-session/spec.md). Keep instance arbitration in `cmd/pingwink/main.go` before opening mutable storage. Mount an initial window with a cancelable startup attempt. Move slow open and local loading off the graph queue. A 200 ms delayed indication belongs to the attempt, not to synchronization or focus. A single Retry starts a new attempt only after the failed one relinquishes resources. On cancellation stop accepting results, release any unclaimed service, and join open work outside the graph before closing shared resources. The existing constructor uses a background context: cancellation cannot be assumed to abort it. Use a context-aware opening seam where supported; do not detach a worker or count a late result as success.

Bind one ready service, preference subscription, tray, notification route and sync start. Keep the existing no-provider path. Treat optional storage as a separate, **unapproved activation** after recovery, retry, shutdown and upgrade tests; exercise the provider contract with fakes only. Do not infer availability, trigger migration or replace damaged data. Preserve callbacks, device-code/QR/SAS verification, recovery, diagnostic restart and exit reports. Reject a superseded activation before routing.

One `application/session.New` per authenticated generation owns the account context, open profile and per-target drafts; compose reader, search, upload and room-operation owners at their real lifetime. Share one window selection, not parallel copies per pane. Observe a real sign-in generation change even if logout and same-user login coalesce into one notification. Use service-side identity checks modeled on `matrix/account_session.go`, never user ID alone. Stop admitting work on replacement. Cancel children, remove subscriptions, revoke presentation and prevent old callbacks from touching the next sign-in. Capture final eligible local anchors before invalidation on normal exit; flush preferences, drain owned work and stop the service before cache teardown. Preserve logout's distinct wipe behavior and the reveal-save drain.

```text
intent on owner → validate target + capture immutable input and ticket
                → cancellable worker on captured service generation
                → one owner post → validate ticket, target and revision
                → update that task only → invalidate its bound observations
```

The service also checks authority before further I/O and publication. Lock store before service where both are needed. No network, waiting, posting, notifying or view callbacks under those locks. A detached snapshot is display data, not continuing authority. Rebuilding tasks on every route change would lose pending work; preserving every inactive renderer would retain observers and duplicate effects. Retain the owners and necessary editors, not two live applications.

### 3. Reflow one workspace around the active task

[R1–R5](../../specs/matrix/rooms/spec.md), [N1–N6](../../specs/clients/navigation/spec.md), [workspaces](specs/ui/workspaces/spec.md), [room management](specs/ui/room-management/spec.md).

Use one search entry, horizontal space tabs and a recent list. Align bubbles by sender ID. Show categories beside Settings content where it fits, and stack pages with Back otherwise. Keep a typed visit path, typed `Store.RoomList` and local command checks. Replace fixture action logs with validated operations. Route Ctrl+K once per window, scope search by request, restore visit and row key on return. Discovery uses the service's depth-one cache; join, creation and invitations wait for authorized membership. Keep permission and inviter checks at activation and dispatch; do not mirror the Matrix graph in navigation.

Keep the reader and editor mounted when available space, language or appearance changes. Use N3 content minima at the current text scale. Preserve the active visit, event plus offset, focus, selection, IME, auxiliary task, form and modal stack. Do not infer reading from layout, copy raw scroll pixels, persist a clamp or delay focus with timers. A superseding interaction cancels restoration. A later save error must not discard newer work.

### 4. Make history publication conditional

[N4–N6 and S3](specs/ui/timeline/spec.md). Bind the selected joined room and optional thread to `state.TimelineTarget` and one `timeline.Open` per open reader. A repeated room through another path does not reopen it. Keep `history.Binding` as the real list boundary; replace fixed labels with client-owned message and update constructors over `history.Cell`. Add a typed observation for measured visible events and interaction cause, distinct from movement requests. Keep page keys, thread opening/closing, pinned cycles, date, search, reply and return-to-live on the correct reader.

1. Resolve local movement first. After hydration, use `BeginLookup` only for a valid missing main event. Date resolution is also a cancellable originating intent: resolve the local-day target before accepting a jump, not by calling today's mutating `JumpToDate` on a worker. Route missing thread results through an explicit thread operation. Preserve the correct side of a hidden marker and exact signed offsets.
2. In `matrix/{focused,jump_date}.go` prepare a detached result containing resolved event, marker side, ordered contents, paging tokens and origin. Use the captured client, not a fresh lookup after scheduling. Delay visible cache changes, follow-up reply loads and notifications until authorized; background preparation cannot clear focus even on a live hit.
3. Post once to the owner. `Lookup.Accept` checks the movement, then invokes a short conditional install returning the real event and marker side. Provide a lock-aware state check on the original bound view, including its opaque membership token, **not just** the room and numeric stream. Under the ordered locks confirm client generation, owner, membership and originating stream atomically with selection of a now-live result or installation of focused state. Do not call the lock-taking `Current` recursively. Reject stale or incomplete state without publishing. Notify and start still-authorized follow-ups after unlocking and outside the synchronous reader callback. Dismiss focus against the exact origin as well.
4. Dispatch `Page` by direction and stream to live older, focused older/newer or exact-thread older. Check tokens and lifetime at service commit as well as `Page.Finish`. A worker must not clear a successor's loading flag. Distinguish initial hydration, end, cancellation and retryable error. Do not infer a page from rendering.
5. Separate `SetScrollAnchor` from `AdvanceReadPosition`, `MarkRoomEnteredRead` and `MarkThreadRead` in `matrix/{readpos,unread}.go`. Measure the actual event, including negative header offsets. Only current, eligible visible reading with user intent can advance progress. Never pass a layout, initial placement, reflow, sync, preview or thread delivery as evidence of reading. Keep explicit Mark Read a separate command.

A provisional window rolled back after an obsolete response would still leak pixels and notifications. Prefer checked installation. Reuse one structural index per changed stream/revision and linear row projection per structural change; constant-time event lookup, bounded keyed cells, local item memos and typed recycling. No `core.Dynamic` around virtual rows. Hold order while dragging but resolve items against current authorization. A drag is not a permission lease. Use real measured heights and test replacement of the same ID. Selection captures stream, origin row, pointer and immutable starting range; release, menu activation, disposal or revoked authority ends the gesture. Revalidate event IDs for every menu and batch action.

### 5. Separate drafts, dispatch and media authority

[T4, S4](specs/ui/composer/spec.md), [S5](specs/ui/media/spec.md). Mount one `compose.Editor` per target. Bind `Changed` and `Publish` to that draft, not a global refresh. Use `Drafts.Composition`, `Select`, `BeginSend` and `Submission.Finish` with the sign-in owner, never an editor worker. Retain UTF-16 order; translate only the Linux range command to ordered extent. Keep native editing mounted. Give focused suggestions and preedit priority. Bind mentions, recent packs, stickers, inline emoji and previews to the same destination. Rank built-in prefixes, bot prefixes, then other built-in and bot results; insert explicit targets for collisions. Use current `BotCommands` and `ExecuteSlashCommand`, not a second parser.

At submission recheck authority, preview policy, relation, readiness and current revision. Map immutable input to the existing text, edit, sticker or media operations. Capture target-bound transfer handles, not file paths in a row. Keep confirmed parts separate from failed ones, so retry cannot silently resend successes. A worker cannot change destinations when a form or field vanishes. Revalidate generation before follow-up uploads or sends; a result may finish its own work without clearing newer typing.

Resolve protected media only at the authorized service edge using the current event and policy; use the existing reveal and cache owners. Visible subscriptions cancel on hide/reuse; explicit downloads have task lifetime. Decode for actual display size away from paint. Separate public About assets from account media and native clipboard/file access. Use `SetImageCacheLimit(int64(mb) << 20)` on startup and effective changes in addition to the service budget. Avoid a second physical cache or a total-process-memory claim.

### 6. Preserve changes by field and by effect

[Profile T2–T3/S7](specs/ui/profile/spec.md), [preferences T5/S8](specs/ui/preferences/spec.md). Use `Session.OpenProfile` once per form. Bind each field's own revision and read/write ticket, including clear and re-edit to the same value. Do not copy all profile fields on name edit or cancel. Saved A and dirty B coexist. Use explicit conflict resolution and preserve unknown and localized data for `chat.commet.profile_banner`, `io.fsky.nyx.pronouns`, `gay.fomx.biography` and `chat.commet.profile_status`. A private backdrop is never public input. Revalidate the image selection before and after upload. Keep remote identity views and account editing independent.

Keep one preferences writer. Share privacy/security content without conflating transport, account preference, local key storage, device trust or actual upload readiness. Bind service facts to the right settings destination. Wait for the expected unique loaded device before action or absence assertions. Keep version activation, developer visibility, diagnostics and the palette shortcut explicit. Preserve the current properties migration by default: upstream `4d9d16d` would require a separate compatibility decision, a revised delta, paired migration and tests, toggle and all message/reply/status gates together. A partial switch could expose or hide the command unexpectedly.

### 7. Share the design, not effects or a picture of the UI

[D1–D5](../../specs/design/components/gtk/spec.md), [C1–C6](../../specs/design/foundations/color/spec.md), [interaction](specs/ui/gtk-interaction/spec.md), [preview](specs/ui/palette-preview/spec.md). Rebuild the reviewed `runtime.BindDesign`, `gtk.Design.Attach`, foundation roles and scoped native editor styles. One window observes public desktop facts. GTK work runs on GLib's main context, immutable results return to the graph, and neither queue waits synchronously for the other. No global CSS, polling, desktop mutation or GTK initialization in headless models.

Use one catalog of typed targets from `ui/foundation/color`, labels in `developer/palette`, overrides keyed by the active source parameters and polarity. Bind relevant targets directly to each real part. Resolve both polarities on meaningful changes, not each keystroke. Reserve explicit zero for transparent edits. Keep raw bytes, reveal actual inheritors and contrast warnings. No implicit color coupling. Use role typography, monochrome symbols, neutral containers, scoped overlays and reduced-motion feedback in both clients. Generate locale lookup from the two sources, not hand edits.

The app supplies the normal page entry to `developer/preview`; the inspector owns controls outside that scene. Supply a separate synthetic store, sign-in, virtual clock, local media, in-memory preferences and local actions. Build a complete effect boundary **before** mounting: file dialogs, external links, desktop notifications, native clipboard including paste and context menus, diagnostics, exports, network, shortcut recursion and drag/drop cannot bypass it. Unavailable actions fail closed. Do not pass a real service, credentials, real preference writer or a fallback-to-live callback. Keep the scene at the requested viewport, not the inspector remainder. Compare the same constructor and inputs with the normal fixture, not a second renderer or a captured image. A preview flag in every component would be both brittle and unsafe.

### 8. Preserve upstream intent without importing upstream pages

The [29-entry ledger](../sync-upstream-services/ui-handoff.md) remains the commit-level reference. These are proposed consumer destinations; service tests are retained, not repeated as implementation tasks.

| Upstream entries | Destination or explicit boundary |
| --- | --- |
| f6f46fb, e6c7630, 09d6690, 73d19e9 | Startup failure, delayed progress, cancellation, unlock simulations. Real provider activation and downgrade planning remain separate. |
| 2a57c68, 24ad99d, 58c2764, 5641c1d, bbcf6de, c496632, 0db58f4 | Security, identity, devices, backup and observed server transport. |
| f3790c1, 71bbd38, c6699bb | About, public portraits, embedded license, developer grouping and diagnostics cost. |
| 30d82f5, dca7699, e7ae251, ecfdce2, 6794560 | Commands, insertion and errors. Formatting carries no product behavior. |
| f9875d6, 8575fa6 | Frontmost pointer ownership and selection-origin regressions. |
| 4d9d16d, caf334a, 7c96ac5 | Preserve current properties migration unless independently approved; new memory choices and live toolkit budget. |
| e7f82c5 | Group creation from the browser, uncertain result and synchronized membership. |
| 2385ee3, 2f281d9, 7b93076, 3d1bf9a | Preserve Windows boundary, no feature inferred from intermediate pin, verify Linux partial redraw and animated retention separately. |

### Evidence behind these choices

- [Go module layout](https://go.dev/doc/modules/layout) supports internal packages and command separation; it does not mandate the proposed leaf rule. [GNOME browsing](https://developer.gnome.org/hig/patterns/nav/browsing.html) and [AdwNavigationSplitView 1.7](https://gnome.pages.gitlab.gnome.org/libadwaita/doc/1.7/class.NavigationSplitView.html) inform Back and collapse behavior. Pingwink uses N3's own sizing, not Libadwaita widget calls.
- `go.mod`: Go 1.27.4, nsgo replacement `d97e5fccfdc1`, gomuks `c79c9587d30f`. Pinned nsgo `core/list.go:90–108` distinguishes approach from a new count; `core/image.go:213–214` limits unkept data, not process memory; Linux `editing.go:672–735` reports ordered bounds and clamps reversed commands. These are evidence, not permission to import private toolkit code. Recheck if pins change.
- [Matrix 1.16 spaces](https://spec.matrix.org/v1.16/client-server-api/#spaces) and [receipts](https://spec.matrix.org/v1.16/client-server-api/#receipts) underpin R1–R5 and N5. Product ordering, interaction and timing are Crychic choices. C2 identifies the exact dynamic-color reference and samples. Use the [acceptance contract](../../specs/acceptance/verification/spec.md) for V1–V7.

## Risks / Trade-offs

- **Missing original evidence** → The earlier rewrite baseline is unavailable at its recorded temporary location. Recover and authenticate it against the original manifest and provenance (recorded archive SHA-256 `6940ade457c6c2c43c293be94911e6358ef97448807e27565d52085279a91efd`). A fresh backup protects current work but does not establish V1/V5. Keep the original comparison open if recovery fails.
- **Incomplete source or conflicting authority** → Do not guess what `user.md` says. Confirm it or the intended source before approval. Current AGENTS.md and N4 agree on alignment; if a still-binding contrary rule is found, leave the affected presentation open. Never count a substitute as complete.
- **Broad replacement masks dropped actions** → Map old test cases and entry points to new owners and assertions, not file counts. Preserve behavior even when the fixture changes. The private reset copy preserves all prior assertions. Record any approved supersession before accepting its replacement.
- **Dependency changes distort timing or pixels** → Match pinned inputs across paired runs, isolate source versus dependency effects and retain failed evidence. Software-rendered results cannot establish hardware frame delivery, physical IME direction or assistive technology behavior.
- **Untracked code omitted from packaging** → Compare actual Git and complete-source inputs without staging. Exclude session exports, recovery files and private tool state before any Nix input is made. A successful path build does not fix an unsuccessful Git build.

## Migration Plan

1. Preserve independent private source and document backups and check them before the authorized reset. Keep the assertion ledger and protect the index and recovery files. Use the OpenSpec index and reviewed deltas, not the historical entry or backup as implementation material.
2. Restore the production entry in the first implementation batch. Wire cmd/pingwink to ui/app and mount the workspace using the same authenticated operations. Verify startup, room entry, reading, editing and reflow from that path in isolation. Do not build a selectable second renderer.
3. Deliver each remaining S1–S9 workflow through this entry. Include the thread editor, interrupted context lookup, Settings reflow, Profile regressions, preview parity and both positive and negative cases. Batch implementation, review and verification by usable feature. Reconcile the independent assertions and remove obsolete resources. No implicit preference or credential migration.
4. Before release run the authorized V1–V7 batches, both source forms and two-way trace. A failed gate blocks release, not unrelated work. Revert only reviewed changes against the protected working baseline if authorized; do not reset a dirty checkout, erase user files, install a hidden fallback or downgrade a migrated profile. User acceptance, publication and archival remain separate.
