# Surface contracts and coverage matrix Specification

## Purpose

Define surface contracts and coverage matrix for the Linux client, including the responsibilities and acceptance conditions of S1–S9.

## Requirements

### Requirement: Surface contracts and coverage matrix

Pingwink SHALL satisfy S1–S9 below in implementation and acceptance.

#### Scenario: Surface contracts and coverage matrix in use

- **WHEN** a surface is submitted for acceptance
- **THEN** both compact and wide layouts provide the entry, expected outcome, error recovery and return path with the required evidence


Apply E1–E5, T1–T5, N1–N6, D1–D5 and V1–V7 throughout. `cmd/pingwink` launches `internal/ui/app`. The app supplies scoped operations to `internal/ui/runtime`; the workspace, history and settings leaves own the routes. [A2](../../architecture/packages/spec.md) assigns builders to `internal/ui/client`, `internal/ui/features`, `internal/ui/components`, `internal/ui/design/material` and `internal/ui/developer`. Owners pass typed state and callbacks to controls, not service clients to render functions. Service operations stay in `internal/matrix`; state queries in `internal/state`. No feature is complete until both widths have a reachable entry, the indicated result, a return path and evidence for applicable permission, loading, empty, retry, error and keyboard cases. Reflow the same controls without duplicating pages.

| ID | Entry and operations | Observable result and constraints |
|---|---|---|
| S1 | Launch, existing session, homeserver/login, device code, callback, verification chooser, QR, SAS, recovery, device list and sign-out | Restore bounds and explicit target; no unexpected room selection. Offer only supported methods, preserve cancel/retry and return paths, show sign-in status and localized failures. Confirm target devices, keep secrets private and reset account-bound state on transition. Test with synthetic services only. |
| S2 | Horizontal space tabs, All, Direct, subspaces, invitations, room rows, filters, server notices, Ctrl+K local search and separate directory discovery | Follow R1–R5 and [M6](../../matrix/sync/spec.md). Ctrl+K searches joined rooms, direct contacts and recent local messages only. Support favourite, priority, mute, unread and mentions and scope filters. Directory discovery requires a separate explicit action outside the local search contract: server/network choice, pagination, joined and people results, address lookup, unjoined summary and explicit join. Offer accept, decline and block with the correct inviter. No implicit joins. Preserve selected room and search return position. |
| S3 | Room header, timeline and message menus, history, pinned bar, date picker, in-room search, messages, replies, threads, unread pill and receipts | Preserve chronological sender identity, replies and jumps, rich text, Matrix entities, URL boundaries, emotes, notices, calls, status grouping, day/marker rows, edits/redactions, reactions, stickers, pins, thread list and thread-specific read state. Correct target for click, keyboard, menu, selection, copy, forward, export, delete, report, properties and event source. Confirm destructive operations. No moving a held reader. |
| S4 | Main and thread composers, reply/edit banners, keyboard suggestions, emoji and sticker picker, uploads and preview cards | Preserve plain/formatted send, supported commands, disabled readiness, cancellation, file picking, drag/drop, paste, progress, retry/removal and edited attachments. Respect outgoing preview policy, encrypted rooms and dismissal. Separate room/thread tasks per T4. Existing recent packs and inline emoji remain usable. Keyboard actions yield to IME. |
| S5 | Attachments, downloads, hidden media, image/video viewer and image editor | Reveal only on policy or explicit action. Preserve file and image retrieval, progress/cancel, supported copy/save, zoom, pan, rotation/editing, video controls, sender navigation and safe dismissal. Unavailable assets show a retry or meaningful failure without exposing a private source. |
| S6 | Room/space details, members, aliases, permissions, join rules, directory visibility, state source, upgrades, leave, moderation and banned list | Keep edit-in-place and explicit confirmation for dangerous actions. Respect actual power levels and capability changes. Keep user and room IDs associated with correct targets. Preserve room notifications, invite, kick, ban, unban, report, ignore, server and member details. No success state on remote failure. |
| S7 | User card, shared rooms, profile settings, account identity, avatar, banner, biography, pronouns, public status, presence and time zone | T1–T3 apply. Preserve public vs private boundaries, independent fields, capability restrictions, exact draft on failure, conflict actions, localized time, read retry and cached information. Check name edit/cancel while other drafts are dirty, concurrent save/typing and delayed avatar or banner results. |
| S8 | Account settings, appearance, notifications, privacy, security, key import/export, devices, storage, server information, development and about | Responsive navigation per N1–N3, retained active pane. Appearance contains exactly mode, color, chat background, blur, animation and language. Keep pattern/image controls under chat background. Retain preview rules, typing/receipts, ignored users, invitation blocking, notification delivery, cache usage and limits, device rename and verification. Preserve gated developer access, diagnostics, version interaction and palette entry per C1–C6. No label duplicating a visible value. |
| S9 | All transient surfaces: dialogs, sheets, confirmations, popovers, context menus, tooltips, loading and empty states, toasts, diagnostics, exit report, badges, tray, notification press and palette window | Recompose in the active design. Restore focus and prior task on dismissal. Respect content and mute settings, activate only the intended room/invite, do not duplicate badges. Scope keyboard shortcuts and subscriptions. Keep desktop effects out of isolated scenes. Observe geometry, activation, clipping and cleanup. |

Task and presentation ownership below follows [A2](../../architecture/packages/spec.md). Task owners validate intent; only app adapters invoke external effects. V2 exercises the operation and failure; V3 exercises the indicated surface at both widths; V4–V7 cover paints, interaction cost, release and dependency isolation.

| Surface | Task or resource owner | Shared presentation under `ui/` |
|---|---|---|
| S1 | Executable for process, app for startup attempt, application/session for sign-in, application/account for challenges | features/account/signin and verification |
| S2 | application/rooms for room, invite and creation commands, application/search for queries, state for discovery identity | features/rooms/browser, search and details |
| S3 | application/timeline for reader and event operations | features/chat/history and selection; reusable content in components |
| S4 | application/composer for draft, composition and submission | features/chat/compose with components/emoji and attachments |
| S5 | application/media for transfer jobs, matrix for authorized cache | features/media/transfers and viewer |
| S6 | application/rooms for administration and membership changes | features/rooms/details, members and moderation |
| S7 | application/account for field tickets and publication | features/account/profile |
| S8 | application/settings for preference actions, config for storage, application/account for identity and device changes | features/settings leaves in A2, with S1 verification and S7 forms |
| S9 | Runtime for the active overlay and focus, platform for delivery, app for effect binding, developer/palette for process edits | design/material for transient controls, developer/inspector and preview for isolated scenes |

The review record must map the old entry inventory to these routes, including any changed semantics and their clause IDs. The inventory is not authorization to keep old view implementations or to silently drop an operation.

### S8. Appearance control path

Exercise `cmd/pingwink/main.go` → `ui/app.Window.Root` → `ui/app.Pages.Mount` → `ui/runtime.Workspace` → `ui/runtime/settings.go` → `ui/features/settings/appearance.Options.Page` → `ui/design/material.Switch`. The page supplies the Blur and Animations choices to the same grouped row constructor. Only the control selects its implementation under [D2](../../design/components/gtk/spec.md). The visit checks that it is current, applies the chosen field through T5 and reads back the accepted value. Neither widget writes preferences or starts a desktop subscription. Verify each effect independently and together, including persistence failure, retry and restart.
