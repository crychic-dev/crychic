# Acceptance contract Specification

## Purpose

Define product-wide evidence for V1–V7. Linux procedures apply to Linux; each additional desktop claim requires evidence on that target.

## Requirements

### Requirement: Acceptance contract

Pingwink SHALL satisfy V1–V7 below in implementation and acceptance.

#### Scenario: Acceptance contract in use

- **WHEN** the original working source cannot be authenticated
- **THEN** the paired comparison remains open and no later snapshot or historical run is reported as the original


Use [engineering](../../architecture/conventions/spec.md) E1–E6. Select the feature clauses using [the index](../../README.md). A test-only scenario may supply deterministic data, mock actions, a clock and a viewport; it must exercise production logic and controls. It must never expose real account data, perform live account actions, or modify the desktop.

## V1. Evidence and timing

Before rewriting, retain the original **working source**, not just HEAD, plus branch, index entries and flags, untracked inputs, missing paths and protected local-file metadata. Keep artifacts outside the checkout. Defer full tests, captures and timing to the appropriate batches. After a substantial group of edits, build and run relevant groups together, diagnose and correct failures. Near completion run the complete checks on the final source. Keep earlier failures distinct from later results. Do not delete, skip, weaken or replace a failed check with a different interaction. If an approved behavior supersedes an old assertion, document the exact conflict and retain equivalent coverage for all unaffected behavior.

For every change record clause, paths, commands, fixture, environment, expected and observed results, evidence location and limitations. Trace all behaviors back to clauses. Missing evidence is not a pass. Mark untested platforms, devices and input methods explicitly.

## V2. State and services

Use pure Go unit tests, synthetic stores, controllable callbacks and local mock services. Cover R1–R5 and T1–T5 with cross-linked and unlinked rooms, a cycle, incomplete hierarchy, multiple pages, removed links, membership changes, empty and filtered results, denied access, retry, stale writes and account changes. Assert outgoing calls and stored values as well as the visible result. Force late completions with synchronization, not timing guesses. For asynchronous list fixtures in S8 wait for the expected unique visible row using bounded nsgo `WaitFor` before activation or negative assertions. Draining already-posted work with `Settle` alone does not establish completion of an external goroutine. Keep all original commands and assertions, including checks that unavailable operations are absent after loading. Exercise preference migration, invalid values and restart separately from in-process changes. Preserve previously tested privacy, publication conflict and cached-data behavior.

Select additional evidence by the changed boundary. These are observations to collect, not claims of existing coverage.

| Boundary | Evidence in addition to the affected user journey |
|---|---|
| H1–H3, M1–M3 | Competing launches, failed open and retry, offline restore, sign-in replacement, trust and backup transitions, pending shutdown and diagnostic isolation |
| M4–M7 | Sync gaps, duplicate echoes, revoked permissions, out-of-order outcomes, local-only search and dismissed notifications; inspect both outbound calls and detached state |
| L1–L3, F1–F3 | Fresh and existing profiles, interrupted and repeated upgrade, cache pressure, file ownership, delayed media and privacy after sign-out |
| B1–B3, U1–U4 | Effective pins, release inputs and notes, artifact identity, full commit coverage and unambiguous batch-to-revision mapping when applicable |

## V3. Interaction and rendering

- Use nsgo model tests for compact and wide geometry and every S1–S9 entry. Exercise activation, keyboard path, pending, empty, error, denied and dismissal states where applicable. Include keyboard traversal, accessible name, role, selected/checked/disabled state, input composition, selection, drag and restoration. Observe actual focus and the event plus offset at the reading position, not just the presence of a page title.
- Cover English, Simplified Chinese and expanded pseudo-locale; narrow (360 logical points), desktop (1024×600), wider windows, continuous resizing through each collapse threshold, scale factors 1 and 2. Compare launch at 160% text with live 100% → 160% → 100% in an open, scrolled page. No clipping of actions, text overlap, accidental return to navigation, lost inputs, focus theft or movement of uninvolved rows. Also exercise reduced motion.
- Capture synthetic native Linux renders with `nsgotest` and `NSGO_TEST_TARGET=linux` in an isolated display. Record renderer and display scale. Inspect keyboard focus, input, menus, room/message states, editor, profile, media and narrow layouts. Compare normal view vs preview using identical frozen state, viewport, fonts, background and motion. Exact geometry and pixels must match for the same content under deterministic conditions. Isolate documented environmental nondeterminism rather than widening tolerances. Model tests do not prove physical latency, actual screen-reader experience or hardware rendering.

### Native controls and shared fallback

For each adapted control record the nsgo revision, host, capability, chosen implementation and any reason for fallback. Test the same production entry and user actions on both paths. A platform flag, simulated change event, native window, cross-build or matching screenshot alone does not establish a working system widget. Missing target evidence remains open for that target.

- At the S8 Appearance rows exercise label, row, control, keyboard and assistive activation separately. Count one accepted change per action, none on value refresh, disabled, cancelled or stale events. Check keyboard traversal in both directions, name, role, checked state, visible focus, independence of Blur and Animations, T5 failure and retry. Preserve the editor, draft, selection and reading offset behind Settings.
- For the macOS native path establish that AppKit hosts an actual `NSSwitch`. Exercise click and drag, Space with keyboard navigation enabled, and VoiceOver. Verify one accessible switch per choice and no duplicate row action. On hosts without a usable system switch exercise the Material fallback, including the Linux native window. An absent, hidden or inert switch is a failure.
- Compare preview and production on the **same** backend with the same capabilities. Across backends compare outcomes and accessibility, not identical widget pixels. Check intrinsic sizing, live scaling, focus, polarity, disabled contrast and both motion settings on each path.

## V4. Color and runtime isolation

For C1–C6 exercise both polarities, automatic and arbitrary manual seeds, the Neutral 2025 reference cases, missing and changed desktop facts, valid black, contrast and transparency preferences, editor and real scene. Verify one-at-a-time overrides with positive and negative targets, dependency resets and all 256 alpha byte values. Check final composites, not just raw swatches. Ordinary text ≥4.5:1, large text ≥3:1, essential control boundaries and state cues ≥3:1 against adjacent colors. Confirm insertion caret and selection visibility separately. Report ratios and exact failing pairs. For system-drawn parts inspect the rendered control against its actual group, not the fallback's palette. Distinguish OS tint changes from changes to application paints or saved seeds. Inspect cross-window isolation, stale editor ownership and release of listeners on close. Preview must produce no external actions.

## V5. Performance

After substantial work, compare the preserved starting tree against delivery source in the same shell with identical pinned inputs. Use `BenchmarkAppearanceInteractions` and `BenchmarkFirstAppearanceOpen` or an explicitly documented binding adaptation with unchanged operations: 80 synthetic Garden messages, 1000×660, English, light/Garden (starting tree: Shigatsu, Pingwink: automatic Neutral 2025 with fixed fallback), reduced motion, `GOMAXPROCS=2`, `GOGC=100`, five alternating before/after rounds, eight cycles per operation, `-benchmem`. Focus, type `garden` and clear; page up/down once and four steps each way; open/close profile, settings and context menu; switch light/dark; time first settings open independently. Exercise responsive reflow separately; never make up a before value. Keep raw pairs, median, range, paired deltas, bytes and allocations. No skipped initialization or unexecuted actions. Investigate consistent regressions, profile and correct attributable hot-path work, and remeasure. Report tradeoffs; unexplained reproducible typing or paging slowdown, input interruption, scroll jump, or repeated unbounded retention fails acceptance. UI graph updates do not measure frame delivery. Record native observations separately.

For a native-control substitution, compare the same page on the same target machine, OS, scale, inputs and motion policy before and after the change. Include opening, toggling and closing Settings repeatedly, typing and scrolling. Record input-to-visible latency, frame delivery, CPU and memory including native allocations and retained views. Keep these observations separate from Go benchmarks. Report missing measurements explicitly. Do not infer a speedup from use of a system widget, fewer Go allocations or measurements on a different OS.

## V6. Release checks

Use `nix develop -c` with the default project flake or the same shell from a complete source snapshot, no lock updates. Run `go build -tags=goolm,sqlite_fts5 ./...`, `go vet -tags=goolm,sqlite_fts5 ./...`, `go test -count=1 -tags=goolm,sqlite_fts5 ./...`, the opt-in native checks and `nix flake check --no-write-lock-file`. Check the actual Linux release package and formatting. Compare the Git flake input with an explicit complete-source path flake when files are untracked. Report each result: a filtered-input failure is not a successful Git build; never stage files just to change the input. Validate path, bytes and permissions against delivery source. No legacy UI path, alternate preview tree, inactive UI implementation or its resources in the release. Review changed paths for unrelated edits, index changes and exposed private material. Exclude session exports, recovery files, private tool state and unrelated artifacts from source inputs before sending a snapshot to Nix. Never alter their checkout originals.

## V7. Change isolation

For each migrated owner, check the [package map](../../architecture/packages/spec.md) and [dependency directions](../../architecture/dependencies/spec.md) against the actual Go package graph, including release inputs. Review exported APIs, control flow and task lifetime, not just filenames. Record remaining transitions explicitly. Compare tagged `go list` imports and transitive dependencies for the executable, app, runtime, client leaves, features, components, any shared layouts, Material controls and their target-specific bindings, foundations, developer tools, application and services. Inspect tests separately. Verify category directories contain no implementation, adjacent tests follow their leaf, and every cross-boundary operation has an owner and observable S1–S9 check. The old root may remain only as an independent reference and the unchanged executable route before cutover, never as an import of the replacement. Recheck the complete graph before delivery. Fail on an unowned task, a forbidden edge, a legacy path, or a duplicated implementation used to avoid a boundary.

| Change | Required evidence of isolation |
|---|---|
| Seed change or override | No page or business changes; unrelated targets and inactive choices unchanged. |
| Button behavior | No protocol or client navigation change; preserve activation and focus tests. |
| Standard control implementation | Inspect the selected target's imports. No new OS branches in pages, duplicate UI tree, task or preference schema change. Retain the shared behavior tests and add target evidence under V3–V5. |
| Adaptive presentation | Exercise compact and wide geometry against the same tasks and facts. |
| Material group or bubble style | No change to system bindings, activation, routing or tasks. Do not build another design language. |
| Pagination policy | Event rendering independent of transport and paging; hold position across insertion. |
| Profile save | No change to unrelated settings or drafts, including edits during a delayed save. |
| Live scaling | No new task, lost selection, focus, composition, draft or reading anchor. |
| Opening the inspector | Identical production page path, isolated data and commands, no mutation of the user's preferences or account. |

The authorized initial source reset changes file retention, not behavioral coverage. Keep independent private copies and account for every valid assertion, including failures, in the replacement suite. The reset backup does not authenticate the original performance baseline.
