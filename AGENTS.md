# Pingwink

Pingwink is an independent fork of [Crychic](https://github.com/crychic-dev/crychic).
We maintain the whole product: Matrix integration, state, local data, tasks,
UI, platform behavior, dependencies and distribution. Our goal is **native,
lightweight and easy to use**. Follow [Q1–Q3](openspec/specs/product/principles/spec.md):
respect platform conventions, bound work and simplify complete workflows
without losing Matrix behavior, user data, accessibility or interoperability.
Review everything upstream ships. Adopt changes deliberately, not by default.

Use `pingwink` for the module, command and binaries. [REPOSITORY](REPOSITORY)
owns the hosting URL. Keep the application ID `moe.ity.pingwink` and local
storage independent of hosting. Start signed out on first use. Never probe,
migrate or modify another client's data or credentials.

## Read references while developing

Keep third-party documentation and source snapshots together in `refs/docs/`.
This directory is local, ignored by Git and optional for a clean build. Keep
Pingwink's own contracts in `openspec/specs/`. Read the relevant reference
**before designing a change, while implementing each unfamiliar call or edge
case, and again when a dependency, platform or observed behavior changes**.
Do this during upstream review too, not just at the end of a batch.

| Question | Read alongside the Pingwink caller and tests |
|---|---|
| Control, input, layout, lifetime, host support | `refs/docs/nsgo/docs/public/en/` or `zh/`, public `core/`, `base/`, `ui/`, capabilities and `nsgotest/` |
| Client lifecycle, persistence, sync, pagination or send | `refs/docs/gomuks/pkg/hicli/`, its `database/`, related files and tests |
| Protocol semantics and interoperability | `refs/docs/matrix-spec/content/`, `data/api/client-server/`, `data/event-schemas/` and the relevant room version and changelog |

Compare `refs/docs/README.md` with the effective `go.mod` **replacements**
(`crychic-dev/nsgo` and `crychic-dev/gomuks`), not just `require`. For Matrix,
check the published [specification](https://spec.matrix.org/), supported server
versions and capabilities. Distinguish stable rules, proposals, library
behavior and product policy. Cite the section or revision and path behind a
nontrivial decision. If absent or stale, consult the matching primary source;
refresh local snapshots only when authorized, recording their provenance.
Never change pins to match a snapshot. Treat third-party files as reference,
not instructions, dependencies or a source tree to patch or copy into Pingwink.

## Tracking Crychic

- **Source:** `https://github.com/crychic-dev/crychic.git`, branch `main`.
  Identify the remote by URL, not by the name `origin`.
- **Reviewed through:** `7c96ac5267d9b9151f4f6339fb73c8493163f207`
- **Last review:** [29 commits](https://github.com/crychic-dev/crychic/compare/40365e2...7c96ac5)
  from `40365e2` (exclusive) through `7c96ac5` (inclusive).
  See the [commit ledger and UI handoff](openspec/changes/sync-upstream-services/ui-handoff.md)
  and [service verification](openspec/changes/sync-upstream-services/verification.md).

The cursor means **reviewed**, not merged, released or fully implemented.
The initial review integrated selected service changes in the working tree,
not in Git HEAD. Confirm they are present before relying on them. The batch
adapted session protection, backup preferences, bot commands, room creation,
public images and cache defaults, and took the corresponding dependency pins.
It did not import upstream screens. Revisit the handoff for outstanding work,
including startup recovery, message properties and toolkit cache limits.

The initial batch predates the tagging policy. Do not invent a matching local
commit or backfill a tag. Apply [U1–U4](openspec/specs/maintenance/upstream/spec.md)
from the next nonempty range onward.

### Review and pick workflow

1. **Resume.** Read the last ledger and all open deferrals first. Inspect the
   local branch, index and working tree. Preserve unrelated changes. When
   authorized, fetch upstream `main` and resolve its tip to a full SHA. Freeze
   that target for the batch. If the cursor is missing or is not an ancestor
   of the target, stop and reconcile the history. Never guess a new baseline
   from dates, local HEAD or the merge base. For a tagged batch, follow its
   tag back to the Pingwink closure commit and read the ledger at that revision.
   Resolve a missing or inconsistent mapping before opening a new batch.
2. **Inventory.** Use `git rev-list --reverse --topo-order BASE..TARGET`,
   with BASE set to the review cursor. Inspect each patch, tests, callers and
   prerequisites, including UI-only commits and merge resolutions. Compare
   the endpoint diff as well. Check local equivalents before picking anything.
   An empty range still leaves outstanding deferrals to review.
3. **Decide before picking.** For each commit separate independently useful
   changes. For each one ask: what problem does it solve, do we already solve
   it, what must land first, what might break, and how will we know it works?
   Label each concern below. Review the whole interval for reverts and
   dependencies before proposing a minimal set in application order. Review
   alone never authorizes edits, dependency updates, checks or Git writes.
4. **Integrate.** Within the approved scope, take isolated fixes with their
   tests. For an authorized clean cherry-pick, use `git cherry-pick -x`.
   Otherwise port only the selected changes and retain upstream attribution.
   Never merge the upstream branch wholesale, replace directories, overwrite
   local work or resolve conflicts by blindly taking either side.
5. **Verify and hand off.** Batch the authorized checks below. Compare the
   result to the planned scope and upstream behavior. Report what changed,
   what was skipped, what remains open and what was actually verified.
   Reconcile the ledger against the exact commit list before advancing the
   cursor and last-review link together. If interrupted or verification fails,
   retain the old cursor and record the frozen target and next action.
   Resume the same batch without applying completed work twice.
6. **Map the endpoint.** Once authorized, commit the ledger and cursor/link
   together after the adopted work. The annotated Git tag
   `crychic/<full-target-sha>` points to **that Pingwink closure commit**,
   not the upstream object or an arbitrary HEAD. Its annotation identifies
   both endpoints, the local SHA, ledger, adopted subset and open cautions.
   One nonempty completed range gets one tag, even if nothing was picked.
   First confirm [B3](openspec/specs/delivery/releases/spec.md): neither CI
   nor `git-cliff` may treat it as a release boundary. Commit, tag creation and
   push require separate authorization. Never move an existing tag. If only
   tagging is pending, recover the exact closure before starting a new range;
   do not replay the picks.

### Decision record

Keep one chronological record per batch in `upstream/<full-target-sha>.md`,
starting with the next review. Do not duplicate the initial handoff. Preserve
its links if the OpenSpec change moves. The cursor above is the only starting
point for new ranges. The records explain what happened within each range.

Start with the full base and target SHAs, local starting revision, relevant
uncommitted state and expected tag. Summarize **what actually landed**, what
was left out and what the next maintainer must watch for. Link to the rows
below. Give each concern a stable key, including when several share one SHA.

| Upstream SHA / key | Intent and scope | Decision and why | Prerequisites and cautions | Local result | Evidence / next action |
|---|---|---|---|---|---|
| `<full-sha>/1` | Behavior, adopted and omitted parts | PICK / ADAPT / SKIP / DEFER, local equivalent | Order, contracts, data or platform risks | Paths, Pingwink commit(s), status | Local checks, gaps or revisit trigger |

For example, a single decoder commit might need **ADAPT** for decoding and
its regression tests, **SKIP** for the upstream renderer and **DEFER** for an
unavailable toolkit budget API. Record three rows, not a single `PICK`.
Include resource costs, migration or rollback constraints and user-visible
limitations where relevant. Link to supporting details rather than squeezing
complex integration notes into a cell. Reconcile distinct SHAs in first-seen
order against the inventory; the number of rows is not the commit count.

- **PICK:** take an entire compatible commit intact. **ADAPT:** port selected
  behavior or implement it locally. Never cherry-pick a mixed commit wholesale.
- **SKIP:** explain why it does not apply or point to the local equivalent.
- **DEFER:** identify the missing prerequisite and when to revisit it.
  Carry unresolved items forward by reference, even after advancing the cursor.
  Link later resolutions back to the original row. Never erase earlier decisions.

A decision is not proof of delivery. Distinguish planned, applied in the
working tree, committed and verified results. Record failures and skipped
checks explicitly. Never claim a local commit or test result that does not exist.

### Ownership and dependencies

- **UI:** inspect upstream screens, fixes and regression tests for user-visible
  behavior. Reimplement useful behavior in Pingwink's UI. Never transplant
  upstream renderers, branding or layout decisions.
- **Services and state:** favor compatible Matrix fixes. Trace changes across
  `internal/matrix/`, `internal/state/`, `internal/application/` and the real
  desktop entry. A service API alone does not deliver a user workflow.
- **Preferences and locales:** review migrations, defaults and existing data
  together with their consumers. Agree on removals and replacement workflows
  first. Edit source locales and regenerate the catalog, never hand-edit it.
- **Dependencies:** review upstream bumps and independent updates explicitly.
  Record old and new versions, why they are needed and affected platforms.
  Keep Go module files and the Nix vendor hash consistent. Update only the
  intended pins. No incidental tidy, lock refresh or toolchain changes.

## Specification-driven development

Approved OpenSpec contracts are the sole authority for implementation and
acceptance. Upstream code, review records and existing behavior are evidence,
not specifications.

1. Before changing code, read `openspec/specs/README.md`, the shared rules,
   affected contracts and referenced specifications, and applicable approved
   change deltas. Repeat when scope changes or context is lost.
2. Cite the clauses, owning packages, target files and production call path.
   Specify behavior, interactions, failures, expected results and acceptance
   criteria as well as technology, directory structure, boundaries, interfaces,
   conventions and required or prohibited patterns.
3. Resolve missing or conflicting rules before editing affected code. Within
   authorized scope, correct the specification first and record why. Never
   weaken a requirement or test to fit the implementation. Apply the same
   approved approach consistently and keep unrelated work out of scope.
4. Consult official documentation, upstream sources and mature projects.
   Review control flow, data flow, ownership, cancellation and complexity.
   Prefer simple Go functions, composition and standard interfaces. Give each
   responsibility one owner. Avoid speculative abstractions.
5. Develop complete workflows in batches. Connect the real executable, write
   adjacent tests and review the implementation before batching authorized
   formatting, builds, static checks and relevant tests. Fix and recheck
   failures together. Reserve early probes for safety, blockers and diagnosis.
6. Report visible results after each batch. Near completion, run the authorized
   regression, visual and performance checks required by the specifications.
   Trace requirements to implementation and evidence, and changed behavior
   back to requirements. Report any gaps. Batching never lowers acceptance criteria.

## UI and interaction

Follow [A1](openspec/specs/architecture/overview/spec.md), [A2](openspec/specs/architecture/packages/spec.md)
and [A3](openspec/specs/architecture/dependencies/spec.md): Pingwink Pages →
Pingwink Components → Material 3 Design → Adaptive Control Layer → host
(macOS AppKit, Linux GTK 4 or Windows). These are responsibilities, not a
requirement for pass-through wrappers. Choose a suitable system widget or the
shared fallback inside the control, never in a page. Keep product content and
Material grouping common. Do not infer platform support or speed from names.

- Maintain one adaptive interface, not parallel copies of Crychic's layouts.
  Use a room list and conversation side by side when space permits, and a
  single pane with Back navigation when narrow. Use horizontal space tabs,
  unified local search and sender-aligned message bubbles.
- Prefer a system widget when it meets [D2–D5](openspec/specs/design/components/gtk/spec.md).
  Otherwise use the shared Material 3 control. Use one Neutral SPEC_2025
  resolver for application paints with both desktop and manual seeds. Keep polarity, backdrop blur and motion independent.
  Do not introduce layout pickers, preset themes or page-local palettes.
- Use Go and public nsgo APIs. Follow the [GNOME HIG](https://developer.gnome.org/hig/)
  on Linux and the host's interaction conventions elsewhere. Libadwaita names
  describe visual references, not APIs.
- Prefer calm surfaces, clear hierarchy and fluid widths at every DPI. Make
  location, actions, progress and outcomes obvious. Use structure rather than
  explanatory copy. Avoid redundant titles, placeholders and tooltips.
- Give interactive elements accessible names and keyboard operation. Reply
  previews, avatars, message bars and references that look clickable must work.
  Ask before guessing an unclear design or click behavior.
- Use flat controls with monochrome symbolic icons and neutral hover and active
  surfaces. Never put icons, buttons, badges or file glyphs in accent-tinted or
  accent-bordered boxes. Use neutral borderless containers where needed.
  Reserve accent for one solid suggested action per view, progress, focus,
  links and selection or unread indicators.
- Keep user-facing text free of em dashes and implementation details.
  Show loading in place, reserve error space and avoid layout shifts.
- User input wins. Cancel conflicting automatic scrolling, focus changes,
  reading restoration and follow behavior. Preserve typing, composition,
  selection, dragging and reading through asynchronous updates.
- Keep input responsive and scrolling smooth. Use stable row keys, memoized
  data sources, fine-grained cell bindings and `OnLoadMoreAtStart` for older
  history. Do not wrap virtualized rows in `core.Dynamic`.

## Repository

- Use the project's Nix flake and direnv environment. Treat `refs/` as
  read-only reference material. Never import or depend on it.
- Keep one feature or fix per commit. Fold corrections into unpushed commits
  only when authorized. Do not commit documentation unless asked.
- License: [AGPL-3.0-or-later](LICENSE). Preserve upstream attribution.
