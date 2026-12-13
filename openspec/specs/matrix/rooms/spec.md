# Rooms and spaces Specification

## Purpose

Define rooms and spaces for the Linux client, including the responsibilities and acceptance conditions of R1–R5.

## Requirements

### Requirement: Rooms and spaces

Pingwink SHALL satisfy R1–R5 below in implementation and acceptance.

#### Scenario: Rooms and spaces in use

- **WHEN** a child edge is removed before selection
- **THEN** the stale action is rejected without revoking access through another valid path


Apply E1–E4, T1 and V2. Matrix [Spaces](https://spec.matrix.org/v1.16/client-server-api/#spaces) and [direct messaging](https://spec.matrix.org/v1.16/client-server-api/#direct-messaging) define the data model. The presentation policies below are client decisions.

## R1. Facts, not ownership

A space is a room with creation type `m.space`. A non-space room may have zero, one or many incoming links. Never add a single parent field or infer membership from a link. `internal/matrix/events.go` publishes the forward children from hicli per parent to `state.Store.SpaceEdges`. Require a nonzero child event row, not merely a validated parent assertion. Drop empty, self and duplicate IDs. A removed child link removes only that path. A canonical parent is not exclusive. On a replacement edge list invalidate discovery even when a child ID is unchanged (its routing may have changed). If the final link disappears and hicli omits an empty replacement, remove revoked links using the changed child state by row ID. Never consume arbitrary timeline history as current state.

Room details may also list a joined space when the child currently declares it with a usable via and the sender has the required power to set m.space.child in that space. Resolve against the local current state and existing power-level checks; ignore unverifiable claims. Deduplicate these and published links in details only, keep each label paired with its ID. Only count children visible as joined, invited or discoverable. Do not infer the type of a hidden target. A room is joined only when present in the current account's joined store. Invitations and permitted public summaries remain separate. Use the direct chat account data reflected by DMUserID, excluding server notices; never infer a direct room by member count.

## R2. Projection

`internal/state/room_list.go` owns a typed scope (Home, All, Direct, Space with room ID) and a read-only room list query accepting filter and order. Return detached values, including summary routing slices. Home and Direct are local views, not protocol IDs. Home honors the saved hide-space-rooms option. All means **all** joined non-space rooms including DMs, favourites, low priority and server notices, no invitations. One row per ID, not a concatenation of categories. Apply an explicit filter, then sort by descending sorting timestamp, case-insensitive name and ID for ties. Also preserve unread-first and name sorting. Never reorder the underlying store from the view, or change activity timestamps for drafts or typing.

A Space query lists its direct linked rooms and subspaces, even empty subspaces. Do not pull grandchildren into this view. Opening a subspace performs a new direct query; path-local cycle detection stops loops, not access from a second parent. Keep every joined space reachable, including components with no natural root. In a room sidebar, sort rooms as requested and subspaces by name/ID. A protocol hierarchy summary keeps the server's depth-first child order restricted to the selected parent; do not reorder this response by activity. A present synchronized edge list (including an empty one) limits these results. Snapshot status previews by value and copy mutable typing and routing slices before unlocking. Browser callers supply typed scopes; malformed combinations return no rows. Direct and Space do not inherit the Home room-kind selector. Explicit filters on All apply only to that view. Retain recursive queries for aggregate unread and existing nonpresentation consumers, not for this projection. Shared rooms count once per distinct-room aggregate, not once per incoming link. RebuildSpacesLocked publishes presence-of-unread and presence-of-mentions as separate booleans on each typed Space entry. Use the same membership, Home hiding, DM and transitive distinct-room scope for both. A pending room invitation can signal activity in Home or Direct, never a mention. No secondary traversal in a space tab.

## R3. Discovery

`internal/matrix/client_space.go` loads the selected joined space only, using a bounded context and the public mautrix Hierarchy API, max depth one. Follow next_batch with unchanged filters until empty; reject repeated tokens, nil responses and failures without publishing partial success. Retain routing servers from valid m.space.child state of the requested parent only. Missing or empty via revokes the edge. Do not manufacture routing servers for missing edges. Do not confuse every summary in a depth-first walk with a direct child. Include discoverable subspaces with their type. Use alias then ID when display name is absent. Deduplicate by ID. Exclude joined or invited IDs when projecting unjoined content. Activity-only filters suppress undiscovered rooms.

## R4. Ownership and retry

Keep one in-flight load per parent and effective account/session, never a global loading flag. One owner controls loading, failed, loaded-empty and loaded-with-results states. Preserve short successful caching (two minutes); do not cache a failure as success. Explicit retry works without automatic request loops. Invalidate stale discovery on edge change, leave or account reset. When leaving a room or declining an invitation, revoke pending and cached discovery from parents listing that child too; the previous membership might have granted extra visibility. Require a fresh successful response before offering a summary again. A late response cannot resurrect links, stale membership or private metadata. No lock held during I/O or notification. Opening a summary offers only permitted actions, never joins or marks read implicitly. No service call for virtual scopes.

`internal/state/discovery.go` owns the per-space request identity, phase and success expiry together with the existing cache. The service supplies a timeout and may revoke work on account or device change, logout, shutdown, edge replacement or leave. Cancellation is nonblocking; never dispatch UI code while locked. Only the current ticket may publish a complete page sequence; clear stale data on failure or revocation. Report permission denial separately from transport failure. Treat missing root, invalid routing or cycles conservatively: reject a missing root, omit unusable links, stop repeated tokens. Explicit retry after failure is distinct from automatic ensure. Use the pinned ID library's server name validation. Do not infer authorization from a cached summary.

### Local command checks

In `internal/application/rooms`, use synchronous value checks at activation, not an additional cache or protocol client. A typed `Command` identifies a joined room, verb and desired setting. Check current membership and space type; a space cannot take room-only actions and a server notice cannot be left. Resolve invitation actions against room ID, inviter, space type and invitation time; never ignore an absent inviter. Resolve a discovered child against the originating joined space, current edge limit, child kind, alias and nonempty routing. Reject a joined or invited child. Clone the routing slice before releasing the read lock. No external operation under that lock. Recheck visit identity and current disclosure in the caller; bind effects to the sign-in per T1. A local check is not a substitute for service authorization. Verify revoked targets before the next rendered update as well as after it.

### Message reference checks

For N4, bind a detached joined room reference by exact room ID or one exact nonempty canonical alias. Ignore names, case-folded matches, invitations, hierarchy suggestions, sender labels and URI action hints as authority. Duplicate alias claims are unresolved. A local match is for opening an already joined room, not a server assertion about alias ownership. Include ID, current alias, name, space type and opaque membership identity shared with timeline binding. A metadata refresh can keep this identity; leave, store clear and rejoin cannot. Never publish a timeline for a space.

In state, allow a detached unique-alias index for rendering. Build it only when alias labels need it, at most once per observed workspace revision, not for each row. Recheck the matched room under the store lock. For an explicit command resolve afresh, including ambiguous or changed aliases before notification. A stale menu or held action cannot follow a new mapping, kind or membership. Keep inspection of an unresolved Matrix link distinct from a published hierarchy edge, directory lookup, invitation acceptance or join. Show only the supplied target, event if any and routing hints in order; keep all of them untrusted. Never implicitly contact a server, fetch a portrait, substitute a cached child or start history for it.

## R5. Checks

Exercise A → R, C; B → R; C → S, A and unlinked T, with R direct. All shows R/S/T exactly once; A shows R and C but not S, B shows R, C shows S, Direct includes R. Removing A → R keeps R under B and All. Add an empty space, duplicate links and a parent-only assertion. Test sorting ties, filters and Home hiding independently, failure versus empty, delayed response after removal/reset, pagination containing duplicate and nested summaries, invitation and join transitions. Preserve access to a currently open room when switching the navigation scope. See N1–N3 and S2 for presentation.
