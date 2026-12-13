# Architecture and scope Specification

## Purpose

Separate Matrix facts and operations, user tasks, product presentation and platform capabilities. A1 defines which decisions can change independently across Pingwink.

## Requirements

### Requirement: Architecture and scope

Pingwink SHALL satisfy A1 below in implementation and acceptance.

#### Scenario: Architecture and scope in use

- **WHEN** available width changes in a signed-in window
- **THEN** the account and tasks remain shared, and only the client determines navigation and page layout


## A1. Independent decisions

Start with [the index](../../README.md). Apply A1–A5 and E1–E6 to every package. The seven responsibilities are **not** a seven-hop call chain. Separate them where a decision can change independently or a resource needs its own lifetime. Existing and newly written code must meet the same contract.

| Responsibility | Input → result | Must not decide |
|---|---|---|
| Domain | Synchronized facts and valid operations → authorized room, event and account projections | Screens, spacing or network scheduling |
| Infrastructure | Protocol, cache and files → state changes or explicit failures | Route, focus or editor contents |
| Application | User intent and sign-in → tasks, validation, command identity and outcomes | Widget identity or placement |
| Client | Shared tasks and available space → pages, navigation and return paths | Matrix membership, persisted draft ownership or visual theme |
| Design | Control meaning and interaction → Material 3 composition, accessible behavior and a suitable control implementation | Matrix permission, navigation or network access |
| Foundation | Source values and environment → component paints, typography, scalable glyphs and motion primitives | Client routing or control behavior |
| Platform | Public OS and toolkit facilities → windows, input, system widgets, desktop facts and effects | Page structure, business rules or implicit preference writes |

### Process and data flow

- `cmd/pingwink` owns launch, instance arbitration, service composition and shutdown. Open local data before network startup. Bind the resulting connection to the window through `ui/app`. [H1–H3](../../runtime/desktop/spec.md) govern process resources and external effects.
- Incoming: homeserver → pinned hicli client and persistence → `matrix` publication → detached `state` queries → task and window bindings. Notify after publication. A view sees authorized facts, not a live database or a transport event.
- Outgoing: user intent → application task → operation bound to the current sign-in → protocol result and sync reconciliation. Local preferences instead go to `config`; a cache hit never substitutes for authority. See [M1–M3](../../matrix/session/spec.md), [M4–M7](../../matrix/sync/spec.md), [L1–L3](../../storage/local/spec.md) and [F1–F3](../../media/transfers/spec.md).
- Distribution selects the host and its bindings, not a second application. A dependency bump or upstream decision cannot silently redefine the product. Apply [B1–B3](../../delivery/releases/spec.md) and [U1–U4](../../maintenance/upstream/spec.md).

### Presentation architecture

```text
             Pingwink Pages
                   |
          Pingwink Components
                   |
           Material 3 Design
                   |
        Adaptive Control Layer
          /        |        \
       macOS     Linux     Windows
       AppKit    GTK 4     Windows host
```

Pages own destinations and return paths. Components own product content such as a room row or reply. Material owns groups, hierarchy and application paints. The adaptive control layer maps each requested behavior to a qualified system widget or the shared fallback through public nsgo APIs. The host supplies the window, native input and platform services. A Windows rendering backend, for example, does not imply a Windows system switch.

These are responsibilities, not a mandatory chain of wrappers. A page may use a standard Material row directly. Keep the adaptive choice private to its control until independent callers justify extraction. A package adjustment must preserve the dependency direction, task lifetime and D2 behavior. Do not add a registry, a second renderer or placeholder platform packages.

Material 3 is the only design language, not an alternative to native controls. The client chooses information hierarchy and navigation across S1–S9. Pingwink owns the room browser, sender-aligned bubbles, settings groups and product actions. Standard controls adapt within that composition under [D2](../../design/components/gtk/spec.md). A platform can change the switch inside an Appearance row without changing the page, preference or task. Available width and text metrics determine what fits. Seed, polarity, blur, motion policy and geometry are independent. D1–D5 and C1–C6 define how accessibility requests constrain the result.

Bind one responsive workspace to the window. No platform selection in pages, product rows or task code. No user-facing native/Material mode. No alternate account store, renderer or copy of a page for preview. Do not build extra platforms or design languages to demonstrate extensibility.

Review the [package map](../packages/spec.md), [dependency rules](../dependencies/spec.md), [lifetimes](../lifecycle/spec.md) and [conventions](../conventions/spec.md) together. Verify the effects of each change using [V1–V7](../../acceptance/verification/spec.md), including the untouched side of each boundary.
