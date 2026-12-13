# Tasks

## P. Pingwink cutover (goal mxlc649k-bf8fel)

Only P1–P10 are active in this batch. Numbered tasks below document the earlier rewrite and its evidence. Dual clients, layout handoff and old color choices are superseded, not pending implementations. Unrelated unfinished work is not accepted by this cutover.

- [x] P1 Inventory inputs and resolve product, navigation, appearance and effects contracts before code.
- [x] P2 Isolate the application ID, module, processes, storage and login metadata.
- [x] P3 Replace branding and artwork; update README, active guidance and generated locales.
- [x] P4 Align Nix, desktop integration, existing packaging and CI.
- [x] P5 Deliver one adaptive browser, unified search and sender-aligned conversation.
- [x] P6 Connect grouped controls and six durable Appearance choices.
- [x] P7 Resolve automatic and arbitrary manual seeds through Neutral 2025 across the application.
- [x] P8 Verify independent bounded backdrop blur and interruptible motion through production controls.
- [x] P9 Remove obsolete implementation, choices and assets; classify residual names.
- [x] P10 Record isolated interaction, rendering, packaging and performance evidence and limitations.

These boxes track remaining work, not historical credit. Use the [design](design.md), its capability links and the [SDD routes](../../specs/README.md). Paths below are under `internal/` unless noted. For each group record clause, owner, changed paths, applicable scenarios, commands, actual results, limitations and evidence location in the work record. Land adjacent tests and both locale sources with the behavior. Batch authorized checks; a task needing unavailable evidence stays open. No checkbox grants authorization for implementation, checks, generation, migration or release.

## 0. Reset and restore the executable first (A1–A5, E1–E6, V1, V7)

- [x] 0.1 Independently restore and verify the private UI and document backups before clearing all UI Go sources and removing the root documentation tree. Check the index, flags, recovery metadata and reset boundary.
- [x] 0.2 Migrate all contracts and guidance into OpenSpec, update project rules and references, reconcile lost coverage and verify links, clause parity and strict validation.
- [x] 0.3 Restore the sole cmd/crychic entry through ui/app. Demonstrate startup, room entry, reading, input and live style switching from the executable with isolated data. Batch the build and checks and report visible results and gaps.

## 1. Establish the continuation boundary (A1–A5, E1–E6, V1, V7)

- [x] 1.1 Reconcile the requested `user.md` or confirmed source with the guide, project contracts, N4 and these deltas. Record the source, conflicts and explicit resolutions before affected implementation; absence is not equivalence.
- [x] 1.2 Protect the current working source independently of Git HEAD. Record branch, refs, index entries and flags, intent paths, untracked inputs, absences, hooks, locks and recovery metadata outside the checkout. Verify a private restore against hashes and modes, excluding session exports, editor files and tool state.
- [ ] 1.3 Recover the original pre-rewrite working-source capture and provenance for V1/V5. Verify the archive digest in the design and the original manifest or independently establish byte equivalence; record any gap without substituting the sync tree or blocking unrelated work.
- [x] 1.4 Map the observed 112 legacy Go sources, 75 test files and other UI entry points to S1–S9, replacements and assertions. Account for every shortcut, preference and upstream ledger entry; identify approved behavior changes separately from missing coverage.
- [x] 1.5 After owner-map approval, align the SDD index, A2/A3, E2, T4, client, surface and verification references with the selected paths. Verify links and that every operation has one owner, permitted dependencies and an acceptance route before moving code.
- [x] 1.6 Reconcile rebuilt packages and adjacent tests with their approved leaves as each caller is bound. Record the retained, revised and rejected responsibilities and an initial direct/transitive import map; reject empty scaffolds, forwarding packages and rebranded legacy UI.

## 2. Establish the new application boundary (T1, D1–D5, S1, S9)

- [x] 2.1 Define the production page entry in `ui/app` and scoped operations for `ui/runtime`. Mount with synthetic state, clock and effect recorders; prove it never invokes the old App, a global host or a live fallback.
- [x] 2.2 Bind `application/session` to authenticated generation in the service adapter. Force logout and same-account/device re-login between observations; assert old tasks, media and posts cannot act on the replacement and cleanup is idempotent.
- [x] 2.3 Connect the existing desktop observation and GTK design to the window. Test observer counts, unavailable or restored portal, black accent, contrast, reduced transparency and motion, late delivery and disposal without initializing GTK in headless runs.
- [x] 2.4 Complete necessary grouped controls, fields, feedback and overlays in `ui/design/gtk`. Exercise primary versus suffix actions, radio traversal, disabled and pending roles, password reveal, Escape, outside presses and focus restoration without double activation.
- [x] 2.5 Bind authorized portraits via a consumer-owned picture contract. Test visible-only requests, density rounding, denied invite pictures, delayed reuse and disappearance of unauthorized pixels; inspect imports for concrete service dependencies.

## 3. Connect both workspace clients (R1–R5, N1–N3, S2)

- [ ] 3.1 Bind real split paths, Home options and direct-child disclosure using `state.RoomList` and `browser.Path`. Replace only the superseded flattening assertion in `TestSidebarGroupsRoomsBySubSpace`: require Parent → Guild Hall → Inner Circle, retained reachability, group collapse persistence and Back.
- [ ] 3.2 Bind combined All, Direct, scope history and account/search header independently. Exercise R5's A/B/C/R/S/T, rootless cycles, notices, invitations, deterministic ties and typing → draft → activity without changing split filters or room order.
- [ ] 3.3 Connect row commands and lazy menus to current target checks. Activate with pointer and Shift+F10 before and after recycling, parent revocation or changed invitations; assert exact outgoing identities or zero calls.
- [ ] 3.4 Compose adaptive panes from client minima, current insets and explicit preferences. Check N3 threshold boundaries at both text scales, keyboard and drag adjustment, reset, preserved user dismissal and no clamp writes. Extract shared geometry only when two compositions use it.
- [ ] 3.5 Replace immediate preference mutation with validated handoff. Rehearse failed binding, late persistence error, rapid reversals and overlapping preedits; verify only the last accepted choice persists and no automatic room operation occurs.

## 4. Join reader and transport safely (N5–N6, T1, S3)

- [ ] 4.1 Bind room and optional thread readers to the retained workspace instead of fixture reading and auxiliary text. Verify same-room re-entry, thread reopen, membership loss and stream replacement create or reuse exactly the correct tasks.
- [ ] 4.2 Separate context and local-day resolution from publication in `matrix/{focused,jump_date}.go`. With held responses prove preparation alone never changes focus, visible summaries or pending replies; retain edit, hidden marker and date fallback behavior.
- [ ] 4.3 Connect `Lookup.Accept` and return-to-live to a conditional install or dismissal against the original bound view and sign-in. Force leave/rejoin, supersession, hydration, closure and input between fetch and install; assert zero stale mutations and no reentrant notification.
- [ ] 4.4 Dispatch real live, focused and thread page tickets through the appropriate Matrix operations. Check short pages, older-at-zero, focused newer, concurrent directions, token exhaustion, interrupted requests, matching loading cleanup and explicit retry.
- [ ] 4.5 Report measured visible events and cause from history. Exercise exact signed offsets through day and unread headers, held prepend, same-sender echo, removal and reflow; verify stale measurements and pending or synthetic anchors are ignored.
- [ ] 4.6 Separate main anchor persistence from room and thread reading. Count mock calls and inspect stored positions for explicit reading, collapsed groups and Mark Read; require zero automatic acknowledgments on restore, resize, handoff, background delivery and preview.

## 5. Prove the first complete conversation (N3–N6, T2–T4, S3–S4, S7, C6)

- [ ] 5.1 Supply production message and update cells from both conversation clients. Verify split self portraits, combined sender-ID alignment, chronological traversal, date and unread splits, two-minute compaction, call separation and collapsible updates with real measured rows.
- [ ] 5.2 Bind one real `compose.Editor` per target to the sign-in drafts. Test reversed UTF-16 selection containing an emoji, reply and edit targets, multiline growth, Up, Page keys, Escape, Ctrl+Enter, composition commit and cancel in both clients.
- [ ] 5.3 Wire authorized text send, edit and reply to immutable submissions. Hold completion across new typing, edits back to equal text, unmount and re-login; require one dispatch, intact newer drafts and an actionable current failure.
- [ ] 5.4 Build the two Settings routes and the navigation control. Switch both ways from a scrolled page and a thread with an unsent reply; assert input identity, focus, history event plus offset, list position and absence of duplicate effects.
- [x] 5.5 Bind the actual Profile form to `Session.OpenProfile` and independent field tickets. Reproduce name edit/cancel with dirty status and invalid zone, plus status A success after typing B. Verify text, errors, saved state, busy state and retry in both clients.
- [ ] 5.6 Mount the same workspace constructor in an isolated preview with local commands and synthetic assets. Compare a room visit, a message, input and Settings with a normal synthetic mount; assert identical controls and no external operations before expanding coverage.
- [ ] 5.7 Run a permitted integration batch using one room reached through two spaces: page back, interrupt a lookup, reply in a thread, switch style, revisit Settings and inspect a paint. Record entry, focus, calls, anchors and drafts across both directions, not fixture labels alone.

## 6. Complete message content and operations (S3, N4–N6)

- [ ] 6.1 Build accessible rich text, Matrix entity, sender, quote, emote, notice, link and status content. Exercise long code, mixed directions, identical display names, URL boundaries, redaction and unavailable content without clipping actions.
- [ ] 6.2 Connect reactions, custom emoji, pinned cycling and hiding, thread summaries/list, read receipts, in-room search and calendar. Test correct destinations, failure and retry, return to live, and no highlight on automatic placement.
- [ ] 6.3 Implement row-origin selection with text selection preserved. Reproduce direction reversal, edge scrolling and release; assert no arming from scrollbar, blank area, sidebar, input, overlay dismissal or a replaced cell.
- [ ] 6.4 Bind accessible actions for copy, forward, export, resend, cancellation, deletion, report, properties and source. Check batch order, confirmation, changed rights, developer visibility, failure and return focus for messages, replies and status rows.
- [ ] 6.5 Validate the real virtual list with delayed image sizes, repeated paging and status changes. Record stable keys and bounded mounting; show that one hover, edit or keystroke does not rebuild the conversation or room projection.

## 7. Complete composition and media (T4, S4–S5)

- [ ] 7.1 Bind mentions and current room bot descriptions to suggestions and existing slash dispatch. Verify prefix ranking, explicit targets, aliases, longest match, localized typed failures, revoked bots, thread relations and preedit priority.
- [ ] 7.2 Compose the inline emoji and sticker picker with recent items, pack tabs, search and virtualized cells. Check pack recycling, recent caps, keyboard return and exactly one insertion or send.
- [ ] 7.3 Bind outgoing link previews to current policy. Test encrypted and ordinary rooms, changed URL, dismissal across visits, denied lookup and revocation before submission; inspect outgoing metadata.
- [ ] 7.4 Connect file picking, paste and drop to per-target attachment tasks. Verify native text paste, one upload per image, progress, edit, replace, remove, cancel, partial failure and retry without resending successes or crossing room/thread boundaries.
- [ ] 7.5 Bind event-scoped reveal and permitted image retrieval. Check redaction, permission changes, sign-out, restart, delayed decode, no protected descriptors in cells and the existing reveal-save shutdown regressions.
- [ ] 7.6 Implement the download surface, file copy/save and viewer. Use synthetic assets to exercise retry/cancel, sender navigation, zoom, pan, rotation, image editing, playback and dismissal without retaining playback or moving the reader.
- [ ] 7.7 Exercise several animated stickers under pressure and Linux partial redraw across scroll-away, return and resize. Record native results separately from service-cache and model evidence.

## 8. Complete discovery and administration (R1–R5, S2, S6)

- [ ] 8.1 Implement Ctrl+K, people, messages, joined rooms, directory, network/server choice and address lookup. Exercise stale query and page responses, empty/denied results and restoration of origin after Back.
- [ ] 8.2 Connect discovery to explicit expansion and retry. Test pagination failure, repeated tokens, parent-only assertions, removed edges, two valid parents and join routing; no partial publication or unauthorized summary.
- [ ] 8.3 Build invitation, blocking, accept, decline and explicit join paths. Check inviter replacement, missing inviter, invite imagery, delayed sync and inability to read unjoined history.
- [ ] 8.4 Connect group creation in both browsers. Assert trimmed inputs, private and encrypted defaults, public joining without listing, duplicate suppression, distinct rejection and uncertainty, and Open only after confirmed membership.
- [ ] 8.5 Compose space and room details, notification overrides, aliases, visibility, join rules, upgrades, permissions and state source. Test edit-in-place, changing rights, accurate target and failure without false success.
- [ ] 8.6 Complete members, server details, banned list, invite, moderation, report, ignore and leave. Verify confirmations, revoked capabilities, notice restrictions, removal of departed content and unaffected other visits.

## 9. Finish account and preference workflows (T1–T5, S7–S8)

- [ ] 9.1 Complete self and other identity pages, shared rooms, avatar, local time, presence and zone actions. Test mixed-direction IDs, supported copy, stale image and zone responses, partial cache failure, capability limits, clear and system-zone selection.
- [ ] 9.2 Bind explicit banner, biography, pronoun and public-status publication. Reapply conflict, retry, discard, changed picture and same-account replacement tests; assert exact fields, unknown data retention and zero private backdrop publication.
- [x] 9.3 Complete Appearance and language controls, system mode, dynamic combinations, all 18 presets, unread preference and private pattern/image workflows. Check independent inactive values, fresh, upgraded, invalid and unreadable settings and restart.
- [ ] 9.4 Connect notification policy and the common privacy/security destination. Check both return routes, ignored users, invitation blocking, typing, receipts, media and link preview policy against current permissions and stored values.
- [ ] 9.5 Bind local protection, trust chain, changed identity, devices and server transport facts. Wait for the unique loaded row before testing actions or absence; verify rename, verification, sign-out and origin changes without inferring trust from account access.
- [ ] 9.6 Connect backup preference and key import/export. Test partial paired writes, first-sync readiness, recovery while disabled, mismatched confirmations, cancellation and stale session results using isolated services.
- [ ] 9.7 Bind storage usage, clearing, disk and item limits and the 64/128/256/512 MiB presets. Observe both service and toolkit updates at startup and on change, including preserved 100 MiB and invalid fallback to 128 MiB.
- [ ] 9.8 Rebuild About and Development with embedded license, entity links, lazy public images, diagnostics cost and restart. Test five-tap gating, current legacy properties migration, all three menu gates, public backoff, dismissal and access revocation. Do not introduce a second flag workflow piecemeal.

## 10. Complete desktop and authentication paths (S1, S9, E5)

- [ ] 10.1 Implement the startup owner used by the new entry. Exercise fast versus 200 ms delayed progress, failed open, one retry, cancellation, late success and cleanup using a fake provider. Assert no default system-store activation or destructive recovery.
- [ ] 10.2 Bind homeserver, password, device authorization, supported callbacks, restore and sync states. Test cancellation, expiry, retry and redacted errors with synthetic credentials and no unintended room selection.
- [ ] 10.3 Complete QR, short authentication string, device choice, recovery and sign-out paths in both clients. Test unavailable methods, changed device, mismatch, back, session invalidation and no stale callback effects.
- [ ] 10.4 Bind tray, permission, notifications, badge and activation adapters. Test duplicate invocation, valid and stale targets, hidden content, mute, invite activation, overlapping spaces and repeated window lifetimes with fake desktop effects.
- [ ] 10.5 Preserve diagnostic and last-exit workflows, bounds, final anchor, preference flush and ordered shutdown. Record call order under interrupted startup, pending saves, quit and logout, including one service teardown and no late UI work.

## 11. Complete appearance and real previews (C1–C6, D1–D5, S8–S9)

- [ ] 11.1 Associate each actual component part and state with the typed catalog and localized usage/origin. Test enumeration, stable IDs, independent selection, unread, portraits, author, link, field and message paints, including negative targets.
- [ ] 11.2 Build the owner-scoped palette tool and Ctrl+Shift+Y entry. Exercise search, inspection versus interaction, shared inheritor listing, exceptions, reset, all 256 alpha values, warning, copy/export and disposal without persistent overrides.
- [ ] 11.3 Expand the isolated production mount to both clients, browser, history, input, settings, menus, dialogs, pending and error states. Instrument every effect including native clipboard, file, public fetch and recursive tools; verify no live access even when a handler is absent.
- [ ] 11.4 Compare normal and preview structure, geometry, state and pixels for matching frozen scenes, fonts, scale, backdrop and actual viewport. Keep simulation labels outside the comparison and explain any mismatch without relaxing tolerances.
- [x] 11.5 Compare dynamic data to the C2 reference, all presets and system states in both polarities. Record actual composite ratios for text, caret, selection, overlays, patterns and photos against V4 thresholds and verify live access preferences and reduced motion.

## 12. Verify the single production route and delivery (E3–E6, V1–V7)

- [ ] 12.1 Close the entry and assertion ledger for both clients, including transient surfaces. Compare replacement behavior to every inventory row, document approved supersessions and prove every remaining operation against the independent pre-reset inventory.
- [ ] 12.2 Verify the entry restored in 0.3 and remove remaining superseded UI, hand-built previews, obsolete adapters and exclusively legacy resources with equivalent test coverage. Inspect the executable graph and startup smoke scenes for a single production route and no fallback.
- [ ] 12.3 Inspect production imports and transitive dependencies with tagged `go list`, including both clients, components, layouts, runtime, developer, GTK, foundation, application and services. Record V7 isolation cases, package leaves, API ownership and allowed platform edges.
- [ ] 12.4 In the authorized locked Nix environment, check formatting and locale regeneration, `go build -tags=goolm,sqlite_fts5 ./...`, `go vet -tags=goolm,sqlite_fts5 ./...` and `go test -count=1 -tags=goolm,sqlite_fts5 ./...`. Record failures, fixes, skips and uncached results separately.
- [ ] 12.5 Run both clients' complete S1–S9 model and isolated native Linux matrix including `nsgotest` with `NSGO_TEST_TARGET=linux`. Record English, Simplified Chinese and expanded pseudo-locale, 360 points, 1024×600 and wider, continuous resize, display scales 1/2, cold 160% and live 100→160→100%, motion, focus, caret and menu captures. Separate physical IME, assistive technology and hardware gaps.
- [ ] 12.6 Compare the authenticated original and delivery trees with V5's identical pinned inputs, 80-message Garden fixture, five alternating pairs, eight cycles, allocation reporting and unchanged first-open and interaction actions. Record raw samples, medians, ranges, paired deltas, separate style-switch costs and any remeasurement after fixes. Leave unproven comparisons open.
- [ ] 12.7 Run authorized `nix flake check --no-write-lock-file` and Linux release checks for Git and complete sanitized inputs separately. Compare paths, bytes, modes and resources; record omissions without staging files, including absence of alternate design selectors and resources.
- [ ] 12.8 Trace every requirement to implementation and evidence and every changed behavior back to its clause. Reconcile the protected baseline, index, flags, refs, absences, release inputs and upstream dispositions. Record strict change validation when authorized and hand outstanding gaps to Cuskiy for acceptance.
