# Engineering contract Specification

## Purpose

Define E1–E6 for product code, platform integration, dependencies and distribution.

## Requirements

### Requirement: Engineering contract

Pingwink SHALL satisfy E1–E6 below in implementation and acceptance.

#### Scenario: Engineering contract in use

- **WHEN** a feature batch is ready for review
- **THEN** the executable reaches it, ownership and cancellation are explicit and the relevant checks run together


## E1. Scope and composition

KISS first. Implement each responsibility once with the smallest correct design. Use ordinary Go functions, explicit constructors and small data types. Group related operations by owner. Extract a shared component when actual callers have the same semantics, interaction and lifetime. Do not introduce an application framework, plugin protocol, UI markup language, reflection-based routing, global service locator, per-widget interface or a flag for every visual difference.

Use Go and the nsgo revision selected by `go.mod`. Follow [D2](../../design/components/gtk/spec.md) through public nsgo APIs: one Material 3 composition, platform interaction conventions and controls where supported. On Linux retain GNOME keyboard, focus and editing conventions. For the UI rewrite, preserve the public startup and service boundary while replacing **every** old UI renderer, composition, style and preview. Earlier source is an inventory and behavior reference, not implementation material. No copied, renamed, wrapped or dormant old UI. Do not rewrite unrelated service code or delete compatible data. Reuse public toolkit primitives, protocol implementations and nonvisual business data where they are the specified source of truth. Never import `refs/`, toolkit internals or temporary snapshots.

## E2. Ownership and allowed dependencies

| Owner | Contract | Forbidden dependency or behavior |
|---|---|---|
| `cmd/pingwink` | Assemble directories, preference store, state store, Matrix service and `internal/ui/app`. Attach each ready service once, outside render. The initial window may precede service readiness. Preserve instance handoff, diagnostics and shutdown. | UI pages and duplicated business policies |
| `internal/state` | Lock-owned Matrix facts, stable IDs, value queries and event ordering. [Rooms](../../matrix/rooms/spec.md) R1–R5. | UI, services, I/O, callbacks into the view while locked |
| `internal/matrix` | Protocol adapters, account-bound requests, sync, caches and invalidation. Publish to state, notify after unlocking. | UI imports, network work under store locks, view lifetimes |
| `internal/application` | Toolkit-free task identity, field revisions and editing rules. Use value snapshots and typed operations, not a second Matrix store. [Tasks](../../application/tasks/spec.md) T1–T5. | nsgo, window globals, parallel network clients |
| `internal/config` | Preference types, normalization, defaults, storage and migration. | Constructing views or resolving platform colors |
| `internal/appearance` | Read-only OS facts through `Snapshot`, `Subscribe` and `WatchToolkit`; isolate OS bindings in platform files. | Choosing navigation, mutating desktop settings |
| `internal/ui/foundation/color` | Resolve typed inputs into semantic and component colors. [Color](../../design/foundations/color/spec.md) C1–C5. | Store locks, service calls, global mutable palettes |
| `internal/ui/app` | Production composition and effect adapters only. [A2](../packages/spec.md) assigns task bindings, navigation, Material patterns, feature pages and scene assembly to separate packages under this tree. Use public nsgo APIs and follow N1–N6, D1–D5, S1–S9 and C6. | Network work during render, widget-local copies of authoritative account state, platform branches in feature pages |
| `internal/locales` | English source, Simplified Chinese translations and generated catalog. | Hand-editing generated lookup code |

Keep a feature's Go files in its owner package. For matching leaf names, use explicit import aliases at the composition boundary. Use lower-case descriptive file names (`room_list.go`, `profile_edit.go`), platform suffixes and build constraints where needed. Place behavioral tests next to the owner in `_test.go`, fixtures in package-local test helpers or `testdata/`. Rendered captures, before/after trees, run logs and profiles belong outside the repository. Keep new permanent contracts under `openspec/specs/`, not in build scripts or a second index.

## E3. Go and nsgo patterns

- Use Go identifiers and Matrix terms consistently (`RoomID`, `EventID`, `Space`), small unexported helpers and types, consumer-defined interfaces at actual service seams. Prefer standard packages and existing public dependencies. Explain non-obvious invariants, not syntax. Preserve project copyright and SPDX headers on new Go files. Format with the project formatter.
- State flows from the owning store or task to a scoped signal, then focused memos and leaf bindings. Commands flow back via typed callbacks. Keep stable nodes while values change; mount conditional content at lifecycle boundaries, not on every revision. Preserve field identity while typing. Build expensive popup children on open. No timers for synchronization, synchronous network calls in rendering, or whole-window invalidation for a keystroke.
- Use `core.List` with stable domain keys, separate row types where needed, memoized snapshots and per-cell bindings for virtual lists. No `core.Dynamic` wrapper around recycled rows. Scope effects and keyboard bindings to their owner. For shared controls prefer nsgo base menu/dialog/radio behavior to custom focus machinery. An icon-only action needs an accessible name; no duplicate tooltip for a visible label.
- Keep localization keys in `internal/locales/en.yaml` and `zh-Hans.yaml`. Regenerate using the declared `go generate ./internal/locales` workflow in the project shell. Keep messages out of business logic, translate errors at presentation time and preserve pluralization and directionality.

## E4. State, resources and failure

One authoritative owner per value. Under the appropriate lock copy only needed state, including mutable slices/maps; unlock before sorting independently owned snapshots, I/O, posting, notifying or waiting. Avoid quadratic rescans for rows and child edges. Do not let a goroutine read live UI signals. Capture immutable request input on the owner thread, perform cancellable work off-thread, post to the owner, and check owner, session, request and edit identity before applying results. Release subscriptions, timers, resources and jobs when their task ends. Cancellation is not a visible error. Preserve edits on failure; provide a localized actionable retry without exposing credentials, paths or private data. T1–T5 apply to every editor.

## E5. Build and collaboration

Use the project's default Nix development shell, locked inputs, CGO disabled and `goolm,sqlite_fts5` as declared in `nix/unwrapped.nix` and `cmd/pingwink/nsgo.yaml`. No developer profile installs, incidental dependency or lock updates, or test-only modifications to dependencies. Each target packages the same interface and only applicable bindings and used resources. A shared fallback for an unavailable control is not a second UI. Do not ship a design selector or infer support for a control from the build target alone. Leave the native Windows graphics backend to nsgo and the collaborating maintainer; keep native APIs out of shared drawing logic and preserve OS build boundaries. Reconcile actual upstream changes through a separately reviewed interface diff, never by copying another tree over the checkout.

Keep the command, module and artifacts named `pingwink`. `moe.ity.pingwink` and user storage identity are independent of hosting. Use the root `REPOSITORY` for project links. Do not probe, migrate or write the upstream client's profile, credentials or preferences. Retain actual upstream copyright, licenses and dependency addresses.

## E6. Review and acceptance

For each change explain the control flow, data source, cancellation and complexity of nontrivial operations. Consult the matching sources in `refs/docs/` or their authoritative equivalents as [AGENTS.md](../../../AGENTS.md) describes. Revisit them at API decisions and when behavior diverges. Record actual revisions, relevant standards and important differences from upstream and mature implementations. Apply [U1–U4](../../maintenance/upstream/spec.md) before adopting any upstream patch. Review code first; batch relevant builds and tests after substantial changes. Apply [Verification](../../acceptance/verification/spec.md) V1–V7. Reject parallel implementations, uncontrolled shared state, out-of-scope changes, missing ownership, dropped behavior, unsubstantiated performance claims and unreviewed exceptions. A test passing is not a substitute for a contract review.

For product changes, deliver each usable workflow through the real entry, not only in a test host. For service or distribution changes, trace the real consumer or artifact and state which integration remains outstanding. Implement, connect, write adjacent tests and review together; then batch formatting, build, static checks and relevant tests, correct failures and recheck. Reserve early probes for safety, blockers or diagnosis. Report visible results and gaps per batch; do not defer integration or reduce final coverage.
