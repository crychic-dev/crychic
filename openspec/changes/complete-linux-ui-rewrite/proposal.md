# Proposal

## Pingwink cutover

The approved [product delta](specs/ui/pingwink/spec.md) and P1–P10 in [tasks](tasks.md) supersede the earlier dual-client and palette plan below. One retained workspace replaces client handoff. One Material 3 resolver feeds desktop controls. A new application identity starts with separate storage, not an upgrade of Crychic. Earlier decisions remain historical context; no earlier green run accepts the new paths.

## Why

Before the authorized source reset, the working tree had a second-generation room browser, reader, editor, profile tasks and GTK controls, but the executable still mounted the old App. Users cannot yet carry one conversation through a live reflow, and a developer preview can disagree with the page it claims to show.

## What Changes

- Finish the Linux rewrite from the existing contracts, not from Git HEAD or from the old widget tree. Reassess the work already in place. Redesign every visible surface, including early failures, transients and tools.
- Deliver one responsive desktop interface through public nsgo APIs. Preserve tasks, input and reading while reflowing the room list and sender-aligned conversation. Use grouped Material surfaces, independent motion and backdrop effects, and a single Neutral 2025 palette.
- First connect actual room and thread tasks to the workspace, including conditional history installation, reading, editing and delivery. Then complete discovery, room management, account, media and desktop flows. Fix both profile draft-loss paths in the shipped forms.
- Carry forward the [service/UI handoff](../sync-upstream-services/ui-handoff.md) as explicit consumer requirements, not as another upstream merge. Keep protected storage activation outside the default cutover. Review the optional message-properties migration as one indivisible choice, not an incidental settings edit.
- Use one typed paint catalog and the actual production pages in an isolated interactive preview. Replace implicit color linking with explicit inheritance and per-target reset.
- **BREAKING**: retire the legacy internal UI package, hand-built preview and recursive sidebar presentation at the verified source reset, preserving independent behavioral evidence and restoring the executable first. Preserve supported workflows, stored choices and service boundaries. No alternate renderer, runtime toggle or downgrade through an older client.

## Capabilities

### New Capabilities

- `ui/pingwink`: independent identity, adaptive client, dynamic appearance and bounded effects.

- `ui/desktop-session`: single-instance launch, authentication, recovery, account lifetime, desktop activation and exit.
- `ui/workspaces`: space tabs, scope visits, one search entry and adaptive reflow.
- `ui/timeline`: chronological presentation, navigation, selection, pagination and evidence of reading.
- `ui/composer`: per-target editing, suggestions, commands and delivery.
- `ui/media`: permission-bound images, attachments, transfers and viewers.
- `ui/room-management`: joining, creation, room administration and membership actions.
- `ui/profile`: independent edits, explicit publication and identity views.
- `ui/preferences`: settings navigation, security facts, compatibility and developer controls.
- `ui/gtk-interaction`: common controls, accessible feedback, desktop facts and independently resolved paints.
- `ui/palette-preview`: editable targets and side-effect-free production scenes.

### Modified Capabilities

The approved cutover consolidates N1–N6 and revises the architecture, surfaces, preferences, paints and acceptance dimensions. The four unarchived Matrix/media service deltas remain separate; this proposal specifies their consumers.

## Impact

The main integration points are `cmd/pingwink`, `internal/ui`, account-scoped application tasks, narrow state/Matrix operations, preferences, locales, platform effects and Linux release inputs. Retain Go, nsgo, locked dependencies, public OS boundaries and existing account data. No second design language, Web or mobile port, Windows renderer rewrite, live deployment or automatic credential migration.

[Design](design.md) distinguishes existing [project contracts](../../specs/README.md), proposed package changes and unresolved source, compatibility and baseline questions. An approved plan is not evidence of implementation or permission to run checks.
