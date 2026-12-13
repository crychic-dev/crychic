# Upstream interface and UI handoff

Source: [official incremental comparison](https://github.com/crychic-dev/crychic/compare/40365e2...7c96ac5), 29 commits. Read paths below at **7c96ac5**, not as instructions to copy renderers. The original working tree already includes local equivalents of changes through 40365e2, including directory search, link previews, Graphite, glycin and display-size decoding. Git HEAD alone does not show that integration. The five private-branch commits concern colors, palette editing and editor ignores. No branch merge is implied.

**Service** means a service, dependency or resource intended for this sync. **Deferred** means visible behavior or UI-dependent wiring, not a completed workflow. Test names refer to upstream unless noted. The record covers both sides of mixed commits.

| Commit | Service or build change | Deferred UI contract and verification |
|---|---|---|
| f6f46fb | Preserve valid local keys; reject read failures, malformed input and destructive creation. | Startup must report failure instead of silently starting fresh. |
| e6c7630 | Profile-scoped optional system storage; retain the provider when reopening the service. | `cmd/crychic/main.go`, `internal/ui/{app,startup,presence}.go`: supply `cx.Secrets()` for crychic.moe after single-instance selection, unlock off the graph queue, post completion, permit one retry at a time, cancel and join workers on exit. Bind only a ready service. Do not activate before failure recovery exists. |
| 09d6690 | gomuks token protection for opted-in storage; migration, refresh, restart and cleanup tests. | Never infer protection from the existence of a local session or assume older binaries can open migrated data. |
| 73d19e9 | None. | Hold the window background for fast startup; show progress only if still pending at 200 ms. Check success, failure, retry and cancellation against `startup_test.go`. |
| 2a57c68 | None. | Privacy and security share a settings destination. Preserve access to all controls and both return paths. |
| 24ad99d | Expose local credential protection status. | Show disabled, protected or unknown accurately in security settings. |
| 58c2764 | Connection and device facts, independent of restored workspace access. | Security status must not treat `Account.Verified` as current signature proof. |
| 5641c1d | Origin-specific observed TLS status. | Connection security belongs in server settings. Distinguish HTTP, unconfirmed, verified, certificate error and unknown. See `server_settings_test.go`. |
| bbcf6de | Device trust chain, current device state and trust refresh. | `settings_matrix_encryption.go`, devices page and dialog: show identity, signature relationships, changed master key and current device trust; see `devices_test.go`, `settings_security_test.go`. |
| 2385ee3 | nsgo 18145ce21ec1: Windows image optimizations. | Preserve toolkit boundaries; Windows performance and pixels require separate native verification. |
| f3790c1 | Embed LICENSE and logo, export license text/SPDX and AppLogo; public image cache/retry service. | Full About page, entity links, avatars, license dialog, environment and diagnostic entry points. Verify lazy fetch, retry and dismissal per `settings_about_test.go`; previews must not fetch public assets. |
| c496632 | MSC4287 stable preference plus inverted Element fallback, preserving unrelated fields. | The account choice is not the local device's current upload state. |
| 0db58f4 | gomuks c79c9587d30f gates uploads on first successful sync and preference read, retaining recovery. | Do not present a preference write as immediate device activation. |
| 30d82f5 | MSC4391 current-state descriptions, membership checks and cache invalidation. | Query BotCommands only for the intended loaded room. Never source suggestions from history. |
| dca7699 | Slash dispatch, explicit bot targeting, aliases, argument parsing, typed failures and room/thread relations. | An existing slash caller can now execute valid bot commands without suggestions. Use the typed error rather than assuming every unmatched name is unknown. |
| e7ae251 | None. | Localize ambiguous bot, ambiguous alias and argument errors; show usage per `bot_commands_test.go`. |
| ecfdce2 | None. | `suggest.go`, `chat_composer.go`: rank commands, disambiguate insertions and keep keyboard and preedit ownership. |
| f9875d6 | nsgo 67459e161ada routes mouse-down to the frontmost target and absorbs presses outside overlays. | Retest dismissals over message rows, menus and scrollbar presses; dependency behavior alone does not implement selection. |
| 8575fa6 | None. | `message_select.go`: arm only on primary down originating on a row, then leaving it and entering another. Clear on release. Scrollbar, sidebar, input, empty area and modal-open leave must not arm. Preserve text selection. See `message_select_test.go`. |
| 6794560 | Formatting of bot tests only. | No separate behavior. |
| 2f281d9 | nsgo e91ddf5e2d02 intermediate pin. | No specific behavior asserted from the bump subject alone. |
| 4d9d16d | Intentionally defer the coupled `internal/config/{config,prefs_store_test}.go` migration change. | Upstream retains show_message_properties independently and requires BOTH DeveloperMode and ShowMessageProperties in message, status and reply menus. Current local migration consumes the old flag. Replace migration, toggle, tests and menu gates together, not piecemeal. |
| 71bbd38 | None. | Development groups: tools, diagnostics including restart, then media memory. |
| caf334a | Memory default/fallback and pre-preference service cap become 128 MiB. Keep valid existing 100 MiB. | Change preset sizes to 64/128/256/512 in `settings_development.go` when rebuilding it. |
| e7f82c5 | CreateRoom options, confirmed ID and uncertain result distinction. | Sidebar entry and `room_create.go`: default private and encrypted, trim required name, optional topic, prevent duplicates, wait for membership sync before Open, distinguish an uncertain outcome. See `room_create_test.go`. |
| c6699bb | None. | Disclose diagnostic rendering overhead in localized descriptions. |
| 7b93076 | nsgo 89d6db07bb3f for GTK4 partial rendering. | Test native redraw after scrolling and resize; a Go build does not verify pixels. |
| 3d1bf9a | nsgo d97e5fccfdc1: Linux image-cache lifetime and eviction for animated stickers. | Exercise multiple visible animations under pressure and scrolling away/back. Do not attribute this upstream fix to app rendering changes. |
| 7c96ac5 | Toolkit API provided by the pin; no new renderer here. | `internal/ui/app.go` follows MemoryCacheMB with `cx.SetImageCacheLimit(int64(mb) << 20)`. Existing service memory limits alone do not update the toolkit. Bind at startup and on changes; do not claim one shared physical pool or total process memory cap. |

The 40 UI paths, `cmd/crychic/main.go`, three locale files and message-properties preference/test hunks are not imported. When implementing deferred workflows use the existing catalog generator for English and Simplified Chinese, check expanded text and migrate unaffected assertions. This record is evidence of upstream behavior, not authorization to adopt a particular page design.
