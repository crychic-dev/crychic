# Replacement ledger

Baseline: [continuation restore](decisions.md), not HEAD. All entries below are **pending replacement evidence** unless individually reconciled later. Each row covers every case in the named test files, including helper fixtures. Cross-cutting assertions follow the relevant operation, not the old package. The 323 top-level test, benchmark and test-host declarations are indexed in the private `legacy-cases.tsv`. This mapping is not a verification pass. Keep the old assertions available independently until [12.1](tasks.md) closes them individually.

## Legacy roots and assertions

Relative to `internal/ui/`. Source stems end in `.go`; test stems end in `_test.go`. Each stem appears once per column. Targets reference the [design](design.md) with task numbers. Both clients must provide the indicated path, failure state, cancellation and return.

| Surface | Target | Source | Tests | Assertions to retain or replace explicitly |
| --- | --- | --- | --- | --- |
| S1,S9 | app, runtime, platform/desktop (2.1–2.2, 10.1, 10.4–10.5) | `app host modal_state tray last_exit diagnostics chat_trace` | `last_exit diagnostics chat_trace test_helpers` | Single initial target, valid return, cancel/join, diagnostic mode, exit report, trace glitches, window reuse. Keep test harness hooks out of production. |
| S1 | features/account/signin, verification (10.2–10.3) | `login login_devicecode qrcode verify` | `login_devicecode qrcode verify` | Server and supported methods, callback, expiry, cancel, narrow QR and emoji comparison, recovery availability. |
| S1,S7,S9 | session, account, platform/notifications (9.1, 9.4, 10.4) | `presence notifications account_notify settings_notifications` | `notifications` | Status versus presence, away timer, local overrides versus push rules, badge totals, stale invite activation, sound and private text. |
| S2 | client/*/workspace, features/rooms/browser (3.1–3.4) | `rail sidebar` | `sidebar` | Selections, groups, chips, direct paths, collapse, restored choices, stay on room, no implicit room, leave and re-entry. |
| S2,S6 | features/rooms/search, browser, application/rooms (8.1–8.4) | `global_search invites server_notices` | `global_search invites server_notices` | Addresses, people, directory paging, target recheck, acceptance/decline/block, server notice banner instead of pinned bar, no Leave. |
| S3 | features/chat/history, application/timeline (4.1–4.6, 6.5) | `chat chat_model chat_layout chat_view` | `chat chat_view chat_model_layout chat_view_snapshot chat_scroll chat_unread` | Position by event, measured layout, stable grouping, disclosure, zero-offset prepend, async context, interrupted follow, retry, in-place revision and benchmark workload. |
| S3 | features/chat/history, rooms/search (4.2, 6.2) | `calendar chat_day_pill jump_date modal_search modal_pinned` | `chat_day_divider chat_day_pill jump_date` | Sticky date while scrolling, fade policy, local calendar, jumps and errors, pin cycling and dismissal. |
| S3 | client/*/conversation, components/richtext, avatar, reactions (2.5, 5.1, 6.1–6.2) | `avatar message_avatar message_row message_status entity_menus reactions read_receipts link_preview` | `chat_message call_events emote plain_links user_pill_timeline user_pill_dialogs read_receipts link_preview` | Correct sender and avatar, structured events, calls, reply and link targets, previews, reactions, receipts, redaction, resend and failure. |
| S3,S4 | client/*/conversation, runtime (4.1, 5.2–5.3, 6.2) | `thread_summary thread_view threads_list` | `thread_summary thread_view chat_reply` | Thread root and count, independent opening, reply, last edit, read and upload target. |
| S3,S9 | features/chat/selection, GTK overlays (6.3–6.4) | `message_actions message_menu message_select message_export message_forward modal_delete modal_forward modal_message_props` | `message_select forward modal_forward` | Pointer origin, range reversal, correct copy, chronological groups, forward selection, gated properties and destructive confirmation. |
| S4 | features/chat/compose, application/composer (5.2–5.3, 7.1, 7.3) | `chat_composer composer_link_preview composer_send composer_state suggest` | `chat_composer composer_link_preview` | Editor sizing, IME, delayed delivery, commands, policy; route cross-tests for pins, members, status, jump and video to 6.1–6.2, 7.6 and 8.6. |
| S4 | components/emoji and reactions (7.2) | `emoji_dock emoji_picker modal_save_emoji` | `picker_grid recent_emoji` | Pack selection, recent limits, grid recycling, custom reaction actions and saving emoji. |
| S4,S5 | components/attachments, features/media/transfers, application/media (7.4–7.6) | `attachments uploads downloads media_preview` | `media_preview` | Consent, preview denial, progress, file readiness, cancellation, encrypted uploads and retry. |
| S5 | features/media/viewer (7.6–7.7) | `image_editor media_view modal_lightbox video_view vector_raster` | `image_editor media_view` | Viewer origin, video duration and teardown, pan/zoom, editing and rotation, decode sizing and no stale imagery. |
| S6 | features/rooms/details, members (8.5–8.6) | `details members room_settings room_source source_view` | `room_settings room_source` | Edit in place, server/state/alias views, permissions, members and room data, no false success. |
| S6,S7 | features/rooms/moderation (8.6, 9.4) | `moderation modal_leave report ignored_users` | `report ignored_users` | Check current power, ban/unban, kick, leave, report event/room/user, confirm block against original target. |
| S7 | features/account/profile, application/account (5.5, 9.1–9.2) | `details_user profile_banner profile_fields profile_hero settings_profile` | `profile_banner profile_fields profile_identity profile_layout profile_read profile_session profile_settings timezone mutual_rooms` | Shared-room visits, cached details, identity and time zone, independent edits, explicit conflict resolution, partial failure and stale upload. |
| S7,S8 | client/*/settings, runtime (5.4–5.5) | `account_settings` | `account_settings settings_navigation` | Independent page and category routes; form retained on collapse, style and scale changes; no name or delayed status draft loss. |
| S8 | features/settings/appearance (9.3) | `backdrop chat_background_image chat_pattern settings_appearance` | `chat_pattern appearance_accessibility` | Private backgrounds, appearance choices, accessible groups, keyboard and selected state. |
| S8 | features/settings/privacy, devices (9.4–9.6) | `devices devices_dialog devices_signout settings_devices settings_privacy settings_security` | `devices privacy_settings settings_security` | Device readiness and identity, sign-out, verification, key import/export, supported privacy toggles and server sync. |
| S8 | features/settings/server, storage, development, about (9.5, 9.7–9.8) | `server_details server_settings settings_storage settings_development settings_about` | `server_settings` | Server entry and unknown states, storage limits, development gate and version gesture; new About and budget checks required. |
| S8,S9 | developer/palette, inspector, preview (5.6, 11.1–11.5) | `palette_editor palette_preview palette_roles palette_session` | `appearance_scene appearance_capture_linux appearance_composite_linux appearance_bench preset_alpha preset_pixels_linux` | Real mounts, stable raw edits, isolation and pixel equivalence; retain V5 operations with adapted bindings. |
| S1–S9 | runtime, foundation/color (2.3, 9.3, 11.1, 11.5) | `schemes theme theme_colors theme_native theme_presets theme_system` | `theme theme_native shigatsu` | Numeric data only, source migration, contrast, runtime and editor binding; no legacy theme or automatic related override. |
| S1–S9 | design/gtk, foundation/icons and locales (2.4, every surface) | `adw adw_controls primitives gtk_menu_linux gtk_menu_other symbolic_icon i18n_format` | `adw_controls symbolic_icon i18n` | Control behavior, live icon size, native menu, language, context-specific feedback, pseudo-locale, placeholders and plurals. |

## Entries outside the old root

- S1/S9: `cmd/crychic/main.go` is the sole production UI import. Instance handoff, callback, restored bounds, diagnostics, signal cleanup, last-exit and cache lifetime stay at the executable boundary; presentation moves to app and runtime. Keep `cmd/crychic/nsgo.yaml`, the assets and license/version inputs in the release checks. Verify one ready bind and one shutdown (10, 12).
- S1–S9: `internal/locales/{en,zh-Hans}.yaml` and generated catalog serve all surfaces. Recheck existing keys during each replacement, including accessibility and error cases. Do not hand-edit generated output. Keep `internal/appearance`'s OS adapters and `internal/instance`, `applog`, `profiling` and `uiprof` as service boundaries, not screen implementations. Matrix video thumbnail extraction is a service dependency, not the viewer. Preserve Windows rendering ownership.
- S1–S9: the reset also removed 153 Go files below the root (90 implementation, 63 test). Review the independent assertion inventory for app, client, components, design, developer, features, foundation and runtime alongside the root cases. Test hosts cannot stand in for the executable. Rebuild the entry in 0.3, review the graph in 1.6 and verify real mounts throughout.

## Shortcut ownership

| Origin | Preserved routing and assertions |
| --- | --- |
| global_search, runtime workspace | Mod+K (Ctrl+K on Linux) once, no interference with composition or open menus. Up/Down repeat and Enter in focused results; Back restores visit. |
| chat, chat_composer | PageUp/Down including repeat, also in the intended focused editor. Enter formatted, Ctrl+Enter unformatted, Shift/Alt+Enter native newline, Ctrl+V text vs file/image once. Empty eligible Up edits latest. Escape cancels only the current reply/edit after transient dismissal. |
| suggest, modal_forward | Tab/Shift+Tab and Down/Up move suggestions with repeat, Enter accepts, Escape closes. Forward uses repeating Down/Up and Enter on its own list. No leakage into chat. |
| message_select, row menus | Escape clears selection; Mod+C copies ordered selected content, not an unrelated text selection. Shift+F10 on the room action targets its menu. Secondary click, drag initiation and release follow the frontmost owner. |
| palette_session, palette_editor | Ctrl+Shift+Y addresses the same tool from owner or tool window. It cannot recurse from a scene. |
| Controls, sheets and viewer | Tab and reverse Tab, arrows, Enter, Space and Escape retain GTK focus/activation and innermost dismissal. Preserve field submit actions for auth, alias, name, zone, status, picker and search. Preserve wheel/Ctrl+wheel zoom, pan and accessible resize steps. |

## Preference round trips

Inventory: all distinct persisted names in `internal/config/{config,dynamic}.go`, including nested records and the legacy input. For each group compare fresh, invalid, legacy and explicit restart values; prove changing another group does not erase inactive choices. Preserve unreadable-file protection and account-local versus synchronized scope.

| Tasks | JSON names |
| --- | --- |
| 3, 5.4, 9.3 | `navigation show_members left_sidebar_width right_sidebar_width last_space home_hide_space_rooms room_sort room_filter unread_only mentions_only hide_muted kind rooms_collapsed low_priority_collapsed not_joined_expanded collapsed_sub_spaces` |
| 9.3, 11 | `theme_source appearance color_scheme accent dynamic_seed dynamic_spec dynamic_style chat_pattern chat_image opacity blur contain language theme` |
| 7.2 | `last_emoji_category last_sticker_pack last_inline_pack last_picker_tab recent_stickers recent_inline_emoji recent_reactions shortcode body url mime width height size pack_room pack_key pack_name` |
| 8.1, 10.2 | `last_homeserver directory_servers last_directory_server` |
| 9.4, 10.4 | `notifications enabled show_content sound rooms presence_mode auto_away_minutes private_read_receipts disable_typing_notifications disable_url_previews url_previews_in_encrypted` |
| 9.7, 9.8 | `media_cache_mb memory_cache_mb memory_cache_items developer_mode show_message_properties` |
| 10.1, 10.5 | `window_width window_height window_x window_y window_placed window_maximized` |

## Explicit differences versus missing evidence

- R2/N1: the old `TestSidebarGroupsRoomsBySubSpace` hides Inner Circle under Guild and exposes Vault at Parent. Require Parent → Guild → Inner Circle with Quest and Vault at their respective direct levels instead. Preserve collapse inside Guild, persisted choice, reachability and other branches. No other recursive behavior is implicitly exempted.
- N4: keep split's self portrait and IRC order; combined is an independent layout. N5 uses keyed list behavior, not the old private layout data structure. Preserve geometry, signed positions, fine-grained isolation, bounded work and interruption cases. Record exact superseded implementation assertions, not a blanket deletion.
- D4/T4: the 36-point action minimum supersedes a 32-point visual minimum, not content capacity or IME behavior. C4–C6: replace automatic linked edits and simulated pages with explicit inheritance, independent reset and actual production scenes. Retain alpha, copy, warnings and both positive and negative target assertions.
- [Upstream dispositions](design.md#8-preserve-upstream-intent-without-importing-upstream-pages) map all 29 [ledger rows](../sync-upstream-services/ui-handoff.md) to candidate consumers, explicit deferrals or pin-only changes. Protected migration and an independent properties flag are not enabled. Security grouping, creation, command UI, drag routing, About, diagnostic disclosure, cache choices and image retention still require application-level evidence. A dependency bump does not count as a UI result.
- The profile draft regressions are defects, not compatibility requirements. Correct them and add both production form cases. Physical IME, hardware timing, assistive technology and original baseline comparisons remain independent evidence gaps until measured.
