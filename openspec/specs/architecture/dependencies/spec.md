# Dependency and API contract Specification

## Purpose

Define permitted dependencies across the executable, services, tasks, desktop and controls under A3.

## Requirements

### Requirement: Dependency and API contract

Pingwink SHALL satisfy A3 below in implementation and acceptance.

#### Scenario: Dependency and API contract in use

- **WHEN** the tagged dependency graph is inspected
- **THEN** the workspace and settings compose shared features without importing runtime, and no application task reaches UI or a concrete Matrix client


## A3. One-way dependencies

A dependency is permission to use a public operation or value, not permission to share mutable internals. Review production imports separately from test fixtures and check transitive dependencies where they can hide a reverse edge. No cycles, dot imports to simulate shared private scope, blank imports for component registration, forwarding packages or legacy adapters.

- The executable composes the process, stores, diagnostics, Matrix service and app. No library imports the command. Keep storage and diagnostic owners independent of rendering and routing; pass data, not callbacks that require a live page. Build and reference trees are not application libraries.
- `matrix` uses the pinned client, state, typed configuration and media cache. It must not construct widgets, open a window, route an activation or depend on application task owners. A headless codec operation under F3 is not control selection. Keep host APIs out of protocol policy and expose ordinary data at that boundary.
- Infrastructure publishes to domain state. Domain state never calls services or views. Application tasks consume value types, context and narrow operations; no nsgo, UI packages, toolkit objects, desktop state or concrete Matrix client. Leaf tasks do not import the sign-in owner. Pass immutable arguments to work outside the owner; route results to that same owner.
- `ui/app` wires concrete services and platform effects to `ui/runtime` through typed operations. No other production UI leaf imports `internal/matrix`, the old UI root or `ui/app`. No runtime import below the window binding. Keep the sign-in generation and its cancellation distinct from any page lifetime. Window runtime supplies scoped observations and binds tasks to controls. The workspace and settings leaves never import runtime. Pass a concrete read model and typed callbacks down; put a required small interface at the consumer when a real seam requires it. No root app, full preferences writer, session-wide service bag or alternate client tree in a row.
- A client leaf may compose features, components, Material controls and foundations. Runtime composes the workspace; shared geometry, if extracted, takes sizes and children only, never a style ID or account state. Features may compose components, Material controls and foundations. Components may use Material controls and foundations. None of these lower layers import a client. Shared UI must have the same meaning, activation, keyboard behavior and lifetime in every caller. Reflow existing content instead of selecting a different client.
- `ui/design/material` consumes foundations, localized labels and public nsgo APIs. It never imports state, Matrix, application tasks, clients or developer tools. The Adaptive Control Layer is a private implementation boundary, not a dependency from pages to a platform. It may use host capabilities and the shared fallback, never product components or page state. Callers supply typed values, labels, state readers and actions, never OS flags, native handles or a backend interface. Prefer a public capability query to platform-name checks. Only constrained bindings may touch OS-specific APIs; they cannot own the page, watch desktop preferences or select a live service.
- Foundations never depend on controls. Color resolution may consume typed preference values, read-only appearance facts and public color types, not IO. Platform bindings must respect OS constraints and D1. Do not import toolkit internals.
- `ui/app` supplies the production page constructor to the inspector with isolated dependencies. Developer tools compose scenes through this input, not through an import back into the app. Normal page code does not import developer fixtures or check a preview flag. A real app action must not be reachable through a missing synthetic handler.

For example, a room cell reads the current detached row, selection and relevant paint. It emits open or menu intent with the captured visit and room identity. The task checks authority again before execution. A menu must not act on whichever row now occupies the index. For a composer, pass only its target's draft operations, never the account session. Submit captures the draft once, not by reading a widget from a worker.

Prefer concrete Go constructors and ordinary functions. No mega-theme, universal widget interface, shared `api` or `interfaces` package, global event bus, homegrown reactive system or generic managers, controllers, helpers, `common` or `utils` used to bypass ownership. Reuse public nsgo layout, rendering, focus, input, signals, lists and popups. Check [V7](../../acceptance/verification/spec.md) before accepting a package split.
