# Tasks

## 1. Establish the sync boundary

- [x] 1.1 Preserve local inputs, index and refs and record UI/platform handoff; compare the ledger with all 29 incremental commits.
- [x] 1.2 Sync Go and Nix pins and embedded inputs; compare all five files byte-for-byte to 7c96ac5.

## 2. Integrate service contracts

- [x] 2.1 Reconcile protection, session trust, TLS, backup, bot state, room creation and media services with local edits. Include service tests and inspect the three-way delta for unaccounted changes.
- [x] 2.2 Bind paired backup writes to one sign-in and add a synchronized replacement test; verify stale writes and publication are rejected.
- [x] 2.3 Adopt the 128 MiB memory default and fallback; add preference tests for missing, invalid and explicit limits while retaining the message-properties migration.

## 3. Verify combined behavior

- [x] 3.1 Build and vet the complete source and run uncached Go tests in the pinned Nix environment, including integrated UI consumers. Record command results and limitations.
- [x] 3.2 Verify the intended path set, protected files, index and branch against baseline, and validate this OpenSpec change in strict mode.
