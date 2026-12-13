# Public images

## Purpose

Provide reusable public pictures without sending Matrix credentials or changing an existing valid cache preference.

## ADDED Requirements

### Requirement: Public image retrieval
The service SHALL fetch public image assets on explicit request using the public network policy and separate cache keys. It SHALL bound download size and concurrency, accept supported raster and SVG images, reuse cached results and back off after failure.

#### Scenario: Cached image
- **WHEN** a caller requests a previously cached valid picture
- **THEN** the memory or persistent cache satisfies the request without a new download

#### Scenario: Invalid data
- **WHEN** the response is empty, oversized or not a supported image
- **THEN** it is not published as a valid picture and immediate repeated downloads are suppressed

### Requirement: In-memory media budget
The default media memory limit and the fallback for invalid preferences SHALL be 128 MiB. Explicit in-range values and the separate disk cache limit SHALL be preserved.

#### Scenario: Existing installation
- **WHEN** a user has explicitly saved 100 MiB
- **THEN** reloading preferences preserves 100 MiB

#### Scenario: Unspecified budget
- **WHEN** the user has no saved memory budget or it is out of bounds
- **THEN** the resulting memory budget is 128 MiB
