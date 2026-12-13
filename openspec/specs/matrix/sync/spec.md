# Matrix synchronization, projections and actions Specification

## Purpose

Define the data path from the [Matrix Client-Server API](https://spec.matrix.org/v1.19/client-server-api/) through gomuks hicli, `internal/matrix`, `internal/state` and the application to the desktop. The cited release documents behavior, not a minimum supported server version. Check the server and room capabilities for each feature.

## Requirements

### Requirement: M4. Publish coherent current facts

Pingwink SHALL use the sign-in's existing hicli sync and persistence path. Do not maintain a second cursor or advance recovery past uncommitted data. Treat sync and pagination tokens as opaque and distinct. A limited timeline can have a gap; neither a short page nor a missing local event proves the end. Respect [N4–N5](../../clients/navigation/spec.md) for paging and independent reader identity.

`events.go` processes current state separately from history and focused results. Publish related facts coherently under the store lock; release locks before notifying, waiting or performing I/O. Readers receive detached projections. Deduplicate repeated events, reconcile edits, redactions, reactions and late decryption by room and event identity. Invalidate affected summaries, quotes, visibility, unread projections and search results. On reset or membership loss invalidate stale streams, not unrelated sign-ins or still-authorized paths. See [R1–R5](../rooms/spec.md).

#### Scenario: Sync overlaps a history page

- **WHEN** an event appears on both paths and current state revoked a permission present in the page
- **THEN** the event appears once, the historical grant is ignored and the stale operation is rejected before dispatch

### Requirement: M5. Confirm effects against the original intent

The service SHALL recheck generation, destination, authority, encryption and capabilities at dispatch. Apply [T4](../../application/tasks/spec.md) to the draft → `SignIn.TextDelivery` → server confirmation → sync path. Keep one transaction identity and prepared payload across retries of the same logical send. Never silently downgrade encryption. Reconcile a matching echo and response regardless of order. Distinguish queued, confirmed, rejected and uncertain outcomes. An uncertain non-idempotent action is not a safe automatic retry.

For replies, threads, edits, reactions, forwarding, redaction, pins, moderation, room and account settings preserve the intended target, relation and permitted fields. Do not forward unavailable or withdrawn content. Check each destination independently and report partial outcomes. Use [room operations](../../../changes/sync-upstream-services/specs/matrix/room-operations/spec.md) for creation and commands. Preserve unknown events without granting them authority or fabricating supported actions. Keep experimental behavior distinct from stable protocol support.

#### Scenario: Confirmation races a retry

- **WHEN** the original response is delayed and the corresponding sync echo arrives first
- **THEN** there is one confirmed message, no duplicate effect and no clearing of a newer draft

### Requirement: M6. Local discovery stays local

The unified search SHALL query only joined rooms, direct contacts and recent locally available messages. A query, miss or partial result must not start server search, member discovery or directory lookup. Directory discovery requires a separate, explicit user action, even if the service already supports it. Recheck membership, redactions and decryptability before showing a hit or snippet and before navigation. Search indexes nominate candidates, never permissions. Preserve the return path and current editor under N1–N6.

#### Scenario: A room name still matches after redaction

- **WHEN** the matching message is withdrawn but the local room is still eligible
- **THEN** the room may remain without the old snippet and neither the change nor the next search contacts a remote directory

### Requirement: M7. Account and ephemeral signals respect privacy

`internal/matrix` SHALL distinguish synced account data and push rules from local choices. Merge only intended fields. Scope profile, ignore, presence, typing and notification changes to the current account and applicable room or device. Do not publish activity from restoration, preview or navigation alone. Stop superseded typing work and honor the user's presence and privacy choices.

`notifications.go` derives eligible candidates from sync and device policy. Do not replay old invitations on catch-up or notify twice for late decryption. Reading, dismissal and loss of eligibility invalidate pending delivery. Apply [H2](../../runtime/desktop/spec.md) at the desktop boundary. Keep room and thread receipts independent of notification delivery and of programmatic scroll restoration.

#### Scenario: A message decrypts after dismissal

- **WHEN** the room was read or muted while delivery was pending
- **THEN** the late result cannot recreate the dismissed notification or expose the hidden preview
