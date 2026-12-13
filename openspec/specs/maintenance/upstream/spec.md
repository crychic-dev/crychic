# Crychic tracking and selective adoption Specification

## Purpose

Make a Pingwink revision traceable to one reviewed Crychic endpoint without treating that endpoint as merged. [AGENTS.md](../../../AGENTS.md) owns the source URL, branch, single review cursor, last record and operating instructions. No duplicate cursor, history rewrite or automatic integration.

## Requirements

### Requirement: U1. Freeze a complete review interval

Each authorized review SHALL start from the recorded full SHA, the last ledger and every open deferral. Inspect local HEAD, index, working changes and equivalents. Resolve the authorized fetch of the source branch to an immutable full target SHA. Require both commits and ancestry. Reconcile rewritten or missing history before continuing. New arrivals belong to the next batch.

Enumerate `git rev-list --reverse --topo-order BASE..TARGET`. Review every patch including tests, merges and resolutions, plus the endpoint diff. Record reverts, superseding commits and prerequisites. An empty interval still requires reviewing open work but creates no duplicate batch or tag.

#### Scenario: The source advances mid-review

- **WHEN** another upstream commit appears after the target is frozen
- **THEN** this batch accounts for exactly the original interval and the next starts after that target

### Requirement: U2. Decide per concern before applying anything

Every upstream SHA SHALL have one or more independently identified decisions in `upstream/<full-target-sha>.md`. A concern is a behavior or dependency that could be accepted, delayed or rejected independently. Split policy, storage, service, presentation, platform binding, tests or packaging when their dispositions differ. Examine local equivalents, user benefit, protocol obligations, risks, version constraints and cost under [Q1–Q3](../../product/principles/spec.md). Record non-applicable dimensions only when consequential. Do not accept a patch solely by directory or commit title.

Use **PICK** for an intact change, **ADAPT** for a local port or partial selection, **SKIP** for a justified exclusion or existing equivalent and **DEFER** for a concrete blocker with a revisit trigger. Only an intact, authorized commit is eligible for `git cherry-pick -x`. A mixed commit is not a clean pick. A decision does not authorize edits or prove delivery.

#### Scenario: One commit couples a decoder, setting and renderer

- **WHEN** Pingwink needs the decoding behavior but not the layout and a toolkit limit is not yet exposed
- **THEN** record the port, layout exclusion and deferred limit separately under the same SHA, with affected tests, memory implications and what would unblock the limit
- **AND** no whole-commit cherry-pick imports the renderer

### Requirement: U3. Make the adopted subset recoverable

The ledger SHALL identify the base, frozen target, local starting revision and relevant working state. Include a concise list of what actually landed, what users can do, operational cautions and unresolved items. For each stable SHA/concern key record intent, disposition and rationale, exact adopted and omitted behavior, prerequisites and ordering, affected contracts and local paths, outcome and evidence. Include compatibility, data, rollback, platform and follow-up requirements where relevant. Distinguish source tests from executed local checks.

Link applied changes to their Pingwink commits when available. Multiple upstream concerns may map to one local change and one concern may need several commits. Record uncommitted paths honestly. Preserve earlier decisions and link later resolutions to the original keys. Carry forward all open deferrals, including those older than the interval.

#### Scenario: A service lands before its settings page

- **WHEN** someone opens the batch record from a later revision
- **THEN** they can identify the service change and tests, see that the page is not delivered, and find the missing binding and revisit condition without inferring status from the decision label

### Requirement: U4. Close a batch once

Reconcile the distinct ledger SHAs in first-seen order with U1 and check every concern against the resulting source and required evidence. Missing authorization, failed verification, incomplete coverage or an unresolved intended integration keeps the batch open unless explicitly reclassified with reasons. Do not skip a required check by changing a label. Preserve the old cursor on interruption before closure. Resume the frozen range, not a newer tip.

An authorized closure SHALL commit the reviewed ledger and cursor/link update together after the relevant implementation commits, including for an all-SKIP or all-DEFER interval. The closure commit is the local endpoint. It need not embed its own hash. Create one annotated non-release tag `crychic/<full-target-sha>` on that Pingwink commit only with explicit authorization and [B3](../../delivery/releases/spec.md) satisfied. Include the full base and target, local endpoint, record path, adoption summary and outstanding cautions in the annotation. Never use a release tag, point at Crychic's object, silently move a tag or equate tagging with publication.

#### Scenario: Closure was committed but tag creation was interrupted

- **WHEN** the next review starts and the expected tag is absent or inconsistent
- **THEN** recover the exact closure commit and ledger before opening a new interval; finish only the missing authorized step or report the conflict
- **AND** never replay adopted changes, substitute a newer HEAD or overwrite an existing mapping
