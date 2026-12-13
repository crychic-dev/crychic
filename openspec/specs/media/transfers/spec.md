# Media access, transfers and cache Specification

## Purpose

Connect Matrix media and local storage to [S4–S5](../../features/surfaces/spec.md). Apply the [media scenarios](../../../changes/complete-linux-ui-rewrite/specs/ui/media/spec.md) and [public image contract](../../../changes/sync-upstream-services/specs/media/public-images/spec.md). A cached file, public picture and authorized event are different things.

## Requirements

### Requirement: F1. Authorize the request and the result

`internal/matrix` SHALL bind each media operation to its intended source and current sign-in. Resolve authenticated requests only for the authorized Matrix destination. Public images and link previews have separate policy and cache identities; never attach account credentials to public requests. Honor preview, invite and reveal choices before fetching and before presentation. Neither a URL nor cached bytes confer visibility. Keep protected content out of user-visible error details.

An avatar or thumbnail subscription follows confirmed visibility and the bound identity. Revoke it on reuse, permission loss or exit. Shared work may continue only for an eligible owner. Decryption, integrity, unsupported format and size failures cannot publish a successful image or poison another representation.

#### Scenario: Two events share the same image

- **WHEN** one is revealed and a late fetch completes after the row was rebound to the hidden event
- **THEN** the second event remains hidden and its reveal state has not changed

### Requirement: F2. Bound each stage independently

`matrix.MediaManager` SHALL bound queued and concurrent work, bytes read, decoded size, failure retention and retries. Reuse eligible results and respect server backoff. Prefer the size needed for display; original bytes are a separate request. Do not block input on network, file work or decoding. Distinguish the in-memory media budget, toolkit/native retention and disk budget. The 128 MiB default and invalid-value fallback apply to media memory only. A stored limit does not prove a decoder or toolkit honors it.

`internal/cache` owns disposable SQLite blobs and managed large files, eviction by recency and expiry, and bounded maintenance. Keep database entries and file ownership consistent through cancellation, eviction and restart. Coordinate active readers and close after workers finish. A missing or corrupt disposable item is a miss, not permission to discard the profile.

#### Scenario: The budget shrinks during playback

- **WHEN** active work pins data while the user lowers a cache limit
- **THEN** eligible entries are evicted without deleting an in-use file, retained costs are accounted for, and released work becomes eligible for eviction

### Requirement: F3. Keep transfer identity through completion

Bind preparation, upload, retry and send to the originating draft and revision. A transfer SHALL NOT follow the current room or a replacement attachment. Apply the destination's encryption policy to content and thumbnails. A successful upload is not a confirmed message. A missing optional codec may omit a thumbnail; it must not change the destination, weaken privacy or fabricate a successful decode.

Keep codec operations independent of controls. `matrix/media_upload.go` currently calls public nsgo video extraction. Treat it as a host capability, not permission for services to import UI or own a window. Keep platform results as ordinary media values. Download or export only on a permitted action, to the intended destination, with safe non-clobbering filenames. Clean up partial outputs without deleting the user's originals.

#### Scenario: An attachment is replaced during preparation

- **WHEN** an old thumbnail arrives after replacement or cancellation
- **THEN** it cannot change readiness, be sent with the new file or start another upload
