# Pingwink specification index

Start with [Native, lightweight and easy to use](product/principles/spec.md) Q1–Q3. This index covers the entire Pingwink product, from protocol and local data to the desktop and distribution. It describes obligations and target boundaries, not a list of shipped features.

Before adding, changing, moving or deleting code read **all shared rules** below, then every affected row and its referenced contracts. Repeat after a scope change or loss of context. The [design guide](../ui-rewrite.md) supplies context, not authority.

## Project-wide contracts

| Work or affected boundary | Required contract | Owners under `internal/` unless noted |
|---|---|---|
| Product scope, simplification and performance tradeoffs | [Principles](product/principles/spec.md) Q1–Q3 | Every affected owner |
| Startup, instance ownership, desktop effects, exit and diagnostics | [Desktop runtime](runtime/desktop/spec.md) H1–H3 | `cmd/pingwink`, `instance`, `ui/app`, `ui/runtime`, `appearance`, `applog`, `profiling`, `uiprof` |
| Restore, sign-in, trust, recovery, backup and sign-out | [Account and trust](matrix/session/spec.md) M1–M3 | `matrix`, `application/session`, `state` |
| Sync, projections, messaging, search, presence and notification policy | [Synchronization and actions](matrix/sync/spec.md) M4–M7 | `matrix`, `state`, `application` task owners |
| Profiles, preferences, persistence and migrations | [Storage](storage/local/spec.md) L1–L3 | `config`, `matrix`, `cache` |
| Retrieval, decoding, budgets, uploads and export | [Media](media/transfers/spec.md) F1–F3 | `matrix`, `cache`, attachment task and view owners |
| Identity, catalogs, dependencies, packaging, CI and releases | [Distribution](delivery/releases/spec.md) B1–B3 | Root metadata, `assets/`, `cmd/pingwink`, `locales`, `nix/`, `.github/workflows/` |
| Incremental Crychic review, decisions, evidence and tags | [Upstream maintenance](maintenance/upstream/spec.md) U1–U4 | [AGENTS.md](../../AGENTS.md) and `upstream/<full-target-sha>.md` |

## Authority and implementation order

Apply the baseline together with relevant approved changes. The [Pingwink cutover](../changes/complete-linux-ui-rewrite/specs/ui/pingwink/spec.md) replaces historical dual-client, palette, effect and identity rules as specified. P1–P10 are not proof of later platform integration. For [complete-linux-ui-rewrite](../changes/complete-linux-ui-rewrite/proposal.md), read its [design](../changes/complete-linux-ui-rewrite/design.md), [tasks](../changes/complete-linux-ui-rewrite/tasks.md) and applicable deltas **in addition** to the baseline. An approved explicit change supersedes only the named behavior. Preserve unaffected clauses. Resolve any other conflict in OpenSpec before editing code. Plans, the guide, earlier decisions, old implementations and test counts are not normative substitutes. No automatic archive or sync.

- M1–M3: [local protection](../changes/sync-upstream-services/specs/matrix/local-protection/spec.md), [session security](../changes/sync-upstream-services/specs/matrix/session-security/spec.md).
- M5/R1–R5 and F1–F2: [room operations](../changes/sync-upstream-services/specs/matrix/room-operations/spec.md), [public images and memory budget](../changes/sync-upstream-services/specs/media/public-images/spec.md).
- S1/S9: [desktop session](../changes/complete-linux-ui-rewrite/specs/ui/desktop-session/spec.md), [historical service handoff](../changes/sync-upstream-services/ui-handoff.md).
- S2/S6: [workspaces](../changes/complete-linux-ui-rewrite/specs/ui/workspaces/spec.md), [room management](../changes/complete-linux-ui-rewrite/specs/ui/room-management/spec.md).
- S3–S5: [timeline](../changes/complete-linux-ui-rewrite/specs/ui/timeline/spec.md), [composer](../changes/complete-linux-ui-rewrite/specs/ui/composer/spec.md), [media](../changes/complete-linux-ui-rewrite/specs/ui/media/spec.md).
- S7/S8: [profile](../changes/complete-linux-ui-rewrite/specs/ui/profile/spec.md), [preferences](../changes/complete-linux-ui-rewrite/specs/ui/preferences/spec.md).
- All visible work: [Linux interaction scenarios](../changes/complete-linux-ui-rewrite/specs/ui/gtk-interaction/spec.md), [palette and preview](../changes/complete-linux-ui-rewrite/specs/ui/palette-preview/spec.md). Consult [the assertion ledger](../changes/complete-linux-ui-rewrite/migration.md) for regression cases.

### Material and native controls

[Material and platform controls](design/components/gtk/spec.md) D1–D5 govern new UI work. Pingwink has one Material 3 interface. A native backend does not make every control a system widget. Choose the implementation per control, not per page or theme. [A2](architecture/packages/spec.md) names the target owner; [V3–V5 and V7](acceptance/verification/spec.md) distinguish shared behavior from platform evidence.

For new work, D2 supersedes the earlier package choice and blanket use of `base.Switch`. C3 distinguishes system-owned parts from application paints. The Linux interaction, contrast and input requirements still apply. The capability ID `design/components/gtk` stays stable for existing links. The current Go package is still `ui/design/gtk`; its target is `ui/design/material`. Neither that migration nor native platform support is established by the cutover results.

## Shared rules for every change

- [Product principles](product/principles/spec.md) Q1–Q3. Consult the relevant primary sources as described in [AGENTS.md](../../AGENTS.md). The local reference directory is not part of the specification or build.
- [Architecture](architecture/overview/spec.md) A1, [package map](architecture/packages/spec.md) A2, [dependencies](architecture/dependencies/spec.md) A3 and [lifetimes](architecture/lifecycle/spec.md) A4–A5.
- [Engineering conventions](architecture/conventions/spec.md) E1–E6 and [verification](acceptance/verification/spec.md) V1–V7. Include behavioral, rendering and change-isolation evidence as applicable.

## Workflow and presentation contracts

| Work or affected boundary | Required contract | Owners under `internal/` unless noted |
|---|---|---|
| Spaces, membership, room queries, direct chats, discovery and invitations | [Rooms](matrix/rooms/spec.md) R1–R5 | `matrix`, `state`, `application/rooms` |
| Sign-in, saves, permissions, drafts, preferences and privacy | [Tasks](application/tasks/spec.md) T1–T5 | `application/{session,account,composer,settings}`, `config`, `matrix` |
| Room browser, reflow, reading and input | [Navigation and reading](clients/navigation/spec.md) N1–N6 | `ui/client/{workspace,settings}`, `ui/runtime`, `ui/features/rooms/browser`, `ui/features/chat/{history,compose,selection}`, `ui/components/avatar`, `application/{rooms,timeline,composer}`, `state`, `config` |
| Desktop facts, controls, interaction, language, motion and accessibility | [Material and platform controls](design/components/gtk/spec.md) D1–D5 | `appearance`, `ui/design/material`, `ui/foundation`, `locales` |
| Sources, component paints, palette tool and production preview | [Color and preview](design/foundations/color/spec.md) C1–C6 | `config`, `ui/foundation/color`, `ui/runtime`, `ui/developer` |
| Launch, login, rooms, conversation, media, people, settings, overlays and tools | [Surface matrix](features/surfaces/spec.md) S1–S9 | One responsive workspace, `ui/features/{account,rooms,chat,media,settings}` leaves, `ui/components` leaves, `application/{search,media}` and other task and service owners in A2 |

## Applying and changing a rule

1. In the work plan cite paths and clause IDs, owner packages, target files, required and forbidden patterns, and observable acceptance conditions. Trace affected user journeys to the surface inventory even when only logic is changing. For infrastructure without a visible route cite the relevant process, data or release boundary instead.
2. An absent contract is not permission to improvise. If this index, a rule or an interface is incomplete, ambiguous, conflicting or infeasible, resolve that within the authorized scope **before** editing affected code. Describe the reason, alternatives, consequences, verification and affected contracts. Update this index when ownership changes. Respect governing project rules and the approved scope; leave an unresolved dependency explicit.
3. A specification becomes normative only after review against the authorized requirements, neighboring contracts and evidence from the applicable standards. Record review and revisions in the work record. Do not retrofit a rule to match a shortcut, add an unrequested feature or weaken acceptance. `../ui-rewrite.md` is design input, not a specification.
4. Verify each applicable clause against implementation and evidence, then trace each changed behavior back to its clause. Correct in-scope deviations and report missing evidence. Unlisted domains need their own approved contract before work there; these documents do not prescribe unrelated subsystem internals.
