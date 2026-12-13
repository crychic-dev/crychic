# Current implementation

[Pingwink P1–P10](tasks.md) are complete in the working tree, pending Cuskiy's acceptance. The [approved delta](specs/ui/pingwink/spec.md) supersedes the dual-client and preset plans. Do not resume the older numbered work or archive this change on that basis.

- [Retired paths and name exceptions](decisions.md#p9-retired-paths-and-retained-names) · [Commands, results and limits](decisions.md#p10-pingwink-delivery-evidence) · [Upstream ledger](../sync-upstream-services/ui-handoff.md). The upstream cursor is unchanged.
- Private evidence: `/tmp/pingwink-work-zRXWWTvl/verify10/` (scenes, search, restart, portal, blur, Go checks and paired measurements) and `flake5/` (builds and isolated launch). The original design screenshot expired; no source-image pixel match is claimed.
- Git-filtered Nix evaluation fails because the new command is untracked. The complete clean path flake passed. Use the latter for review, not the ignored binaries in the checkout. No staging, commits, publishing or migration.
