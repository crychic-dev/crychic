# Pingwink product principles Specification

## Purpose

Pingwink is an independent Matrix client. **Native, lightweight and easy to use** are acceptance criteria for the whole product, including background services and distribution. They are not a promise that every target or workflow is already available.

## Requirements

### Requirement: Q1. Native behavior with one product identity

Pingwink SHALL preserve host input, accessibility, window and lifecycle conventions while presenting one Material 3 interface. It SHALL use supported capabilities rather than OS names as evidence of behavior. A native backend is not proof of a system widget. Follow [A1](../../architecture/overview/spec.md) and [D1–D5](../../design/components/gtk/spec.md).

#### Scenario: The host lacks a standard control

- **WHEN** a setting works on two desktops but only one provides a suitable system control
- **THEN** both expose the same choice, consequence and return path using their appropriate control
- **AND** neither the user's account nor a stored design preference selects the implementation

### Requirement: Q2. Bounded work for a long-running client

Each operation SHALL have one owner, a lifetime, and a bound appropriate to its input. Before adding a cache, worker, observer, index or dependency, identify the repeated work it removes, the cost it introduces, its scope and its release condition. Reuse an existing owner where possible. Do not add a second sync loop, protocol store, UI tree or general framework to avoid a local boundary.

Use [V2–V6](../../acceptance/verification/spec.md) for relevant comparisons. Include cold and restored start, idle sync, large rooms, input during paging, media pressure, repeated visits and exit as affected. Compare matching builds, devices and data. Account for native memory, disk, network requests and frame delivery as well as Go work. No invented budgets or speedup claims. Bound retention independently of visible session age; investigate repeatable regressions before accepting a tradeoff.

#### Scenario: Repeated visits while synchronization continues

- **WHEN** a user opens and closes the same history and settings repeatedly
- **THEN** only the sign-in's sync remains, visit work ends, caches obey their budgets and equivalent idle periods do not accumulate subscriptions, queued work or retained native views

### Requirement: Q3. Simplify the journey without losing the outcome

A simplification SHALL identify the original user intent, the replacement path and affected existing data before removal. Preserve Matrix interoperability, authorization, keyboard access, recovery and privacy. Prefer fewer decisions and one obvious route over exposing internal implementation choices. Require approval for lost behavior, changed defaults or irreversible changes. A capability exposed only by a service is not a delivered user journey.

#### Scenario: An upstream feature does not fit Pingwink's layout

- **WHEN** an upstream change bundles a useful operation with an extra navigation mode
- **THEN** review the operation, its prerequisites, tests and presentation separately under [U1–U4](../../maintenance/upstream/spec.md)
- **AND** an adopted operation is complete only when a user can find it, perform it, understand failure and return without losing work
