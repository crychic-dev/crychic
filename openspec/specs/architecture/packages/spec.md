# Package map Specification

## Purpose

Assign each product responsibility and its public boundary to one owner under A2.

## Requirements

### Requirement: Package map

Pingwink SHALL satisfy A2 below in implementation and acceptance.

#### Scenario: Package map in use

- **WHEN** a new feature reaches the desktop
- **THEN** its implementation and adjacent tests live under its actual owner with a real caller and no forwarding package


## A2. Owners

Paths below are relative to `internal/` except root metadata, assets, distribution and the executable. A directory with Go source is a package, not a folder of unrelated files sharing a prefix. In `ui/`, classify by responsibility and then by feature. Category directories contain only subdirectories. Each implementation and its adjacent tests belong in one leaf package. Create a leaf with its first caller and tests, not in anticipation of another design. The families below assign responsibility; they are **not** a requirement to create empty packages. Keep closely bound controls or operations in their named owner until a smaller unit has independent callers, a clear API and its own tests. Record changes to ownership here first.

| Owner | Owns and exposes | Contract |
|---|---|---|
| `cmd/pingwink`, `ui/app` | The executable owns instance arbitration, service assembly and shutdown. The app owns the production page entry, window construction and generation-bound effect adapters. Provide feature-specific data and operations at the edge. | E2, E5, S1, S9 |
| `instance`, `applog`, `profiling`, `uiprof` | Data-directory lock, launch logs and reports, Go profiles and scoped interaction traces respectively. Owned by the executable, not page lifetimes. | H1, H3 |
| `state` | Locked facts and detached queries; IDs, graph, shared timeline targets, membership-bound event projections and ordering. Own pure Matrix link values, mention boundaries and message URL recognition shared by presentation and infrastructure. No rendering, Markdown generation, preview policy or routing. | R1–R5, N4–N5 |
| `matrix` | Protocol and encryption via the pinned client, generation-bound operations, sync publication, timeline and account persistence, media and search integration. | M1–M7, R1–R5, F1–F3, L3 |
| `config`, `cache` | Typed preferences, private backgrounds and persistence; separately, disposable media blobs, managed files, budgets and eviction. | T5, L1–L3, F2 |
| `locales`, `assets/`, root metadata | Source translations and generated lookup, shipped resources, identity, version, attribution and links. | D5, B1 |
| `nix/`, `.github/workflows/`, root build and release files | Pinned inputs, packaging, CI, artifact and release selection. | E5, B2–B3 |
| `application/session` | Create and end a single sign-in; compose task owners. No catch-all methods for editing, pagination or sending. | T1 |
| `application/account`, `application/composer` | Independent editable profile fields and tickets; per-target drafts and submissions. | T2–T4, S4, S7 |
| `application/{rooms,timeline,search,media,settings}` | Room operations, reading and pagination, search jobs, attachment transfers, settings tasks. Do not duplicate existing service work, store facts or preference I/O. | R2–R4, N5, S2–S8 |
| `appearance`, `platform/{desktop,notifications}` | Platform services. Keep the existing cross-OS appearance source in place, including collaborators' files; no second appearance adapter. Desktop integration and delivery are separate from notification policy and page routing. | D1, E5, S9 |
| `ui/runtime` | Window-scoped subscriptions, selection, task bindings and adaptive pane lifetime. Owns no list grouping, protocol or field logic. | A4–A5, N3 |
| `ui/foundation/{color,typography,icons,motion}` | Palette and catalog, role measurements, scaled symbolic glyphs, cancellable progress and transitions. Use public toolkit values; no widget tree, credentials or desktop listeners in resolution. | C1–C4, D4 |
| `ui/design/material` | Shared controls, preference groups, navigation patterns, overlays, feedback and scoped editor integration. Bind foundations to controls. The Adaptive Control Layer is the private choice of a system widget or the shared implementation inside the control constructor. | D1–D5 |
| `ui/components/{avatar,richtext,attachments,reactions,emoji}` | Reusable product content, including measured portrait visibility in avatar and room-update text in richtext. Takes authorized data and actions; no implicit load, selection or publication. | N2, N4, S3–S5, S7 |
| `ui/client/{workspace,settings}` | Compose the search entry, space tabs and browser, and the responsive settings index and detail pages. History owns sender-aligned bubble layout. No duplicate task owners or presentation selectors. | N1–N6, S1–S9 |
| `ui/layouts/panes` | Only for two independent callers needing the same bounds and divider rules. Until then keep the single allocator in runtime. | N3 |
| `ui/features/account/{signin,verification,profile}` | Authentication, challenges and identity forms, including public and private field boundaries. | T1–T3, S1, S7 |
| `ui/features/rooms/{browser,search,details,members,moderation}` | Shared list and visit mechanics, queries and results, room settings, member lists and authorized administrative actions. | R1–R5, S2, S6 |
| `ui/features/chat/{history,compose,selection}` | Chronological list and measurements, one editor binding per open target, range gestures and batch actions. | N4–N6, T4, S3–S4 |
| `ui/features/media/{transfers,viewer}` | Transfer progress and actions, viewer controls, editing and playback lifetime. | T4, S5 |
| `ui/features/settings/{appearance,privacy,devices,storage,server,development,about}` | Appearance and language, delivery and common privacy/security destination, device actions, storage, server facts, diagnostics controls and product information. | T5, S8–S9 |
| `ui/developer/{palette,inspector,preview}` | Session overrides, localized target and origin labels, and synthetic scene inputs. Preview mounts the production page entry. | C3–C6, S8–S9 |

For example, `ui/features/settings/appearance/mode.go` supplies a labeled boolean choice, not a widget factory. `ui/design/material/rows.go` owns the row, hit area and switch. Keep a capability check next to the control that uses it. Isolate code that actually needs an OS binding in a constrained file such as `editor_linux.go`, not in per-platform copies of the package. Migrate callers and adjacent tests together; leave no forwarding package or second design tree.

Keep general assets under `assets/`, language-specific resources with their owner, release selection under `nix/`, and normative contracts under `openspec/specs/`. No application code in build scripts. See [A3](../dependencies/spec.md) for forbidden imports and [A4–A5](../lifecycle/spec.md) for ownership transfer.
