// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"crychic/internal/ui/login"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic"
	"crychic/internal/config"
	"crychic/internal/config/configtest"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

func loggedInStoreForI18nTest() *state.Store {
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account = state.AccountState{
			Initialized: true,
			LoggedIn:    true,
			Verified:    true,
			UserID:      "@alice:example.org",
			DisplayName: "Alice",
		}
	})
	return st
}

func TestLanguageSettingLiveSwitchAndPersist(t *testing.T) {
	t.Parallel()
	cfgDir := t.TempDir()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{Config: cfgDir}, configtest.PrefsStore(t, cfgDir, config.DefaultPreferences()), st)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	// Sidebar chrome starts in English.
	requireTexts(t, app, "Home", "Unread")

	a.openSettingsTab("general")
	app.Advance(0)

	requireTexts(t, app, "Language", "Follow system")

	// Open the language picker and switch to Simplified Chinese.
	app.Press("id:settings-language-select")
	app.Advance(0)
	app.Press("text:简体中文")
	app.Advance(0)

	// Open settings dialog and underlying sidebar both update live without closing.
	requireTexts(t, app, "语言", "简体中文", "主页", "未读")

	a.prefsStore.Flush()
	if got := configtest.LoadPreferences(t, cfgDir).Language; got != "zh-Hans" {
		t.Fatalf("persisted Language = %q, want zh-Hans", got)
	}

	// Switch back to following the OS language (en-US).
	app.Press("id:settings-language-select")
	app.Advance(0)
	app.Press("text:跟随系统")
	app.Advance(0)

	requireTexts(t, app, "Language", "Follow system", "Home")
	a.prefsStore.Flush()
	if got := configtest.LoadPreferences(t, cfgDir).Language; got != "" {
		t.Fatalf("persisted Language after reset = %q, want empty", got)
	}
}

func TestLanguageFollowsSystemEnvironment(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
	a.openSettingsTab("general")
	app.Advance(0)

	requireTexts(t, app, "语言", "跟随系统")
}

func TestLanguageRestoredFromPreferences(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	prefs := config.DefaultPreferences()
	prefs.Language = "zh-Hans"
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, prefs), st)

	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	a.openSettingsTab("general")
	app.Advance(0)

	requireTexts(t, app, "语言", "简体中文")
}

func TestLoginAndVerificationLocalized(t *testing.T) {
	t.Parallel()
	t.Run("login homeserver step in zh-Hans", func(t *testing.T) {
		st := state.NewStore()
		st.WithLock(func(s *state.Store) {
			s.Account.Initialized = true
		})
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))

		app.Find("text:选择主服务器")
	})

	t.Run("incoming verification in zh-Hans", func(t *testing.T) {
		st := state.NewStore()
		st.WithLock(func(s *state.Store) {
			s.Account = state.AccountState{
				Initialized: true,
				LoggedIn:    true,
				Verified:    false,
				UserID:      "@alice:example.org",
			}
			s.Verification = state.Verification{
				Phase:      state.VerificationIncoming,
				DeviceName: "Laptop",
			}
		})
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))

		app.Find("text:Laptop 请求验证当前设备")
	})
}

func TestLocalizedSidebarTimestampAndPlurals(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.May, 15, 14, 30, 0, 0, time.Local)
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	if got := formatSidebarTimestampAt(en, now.AddDate(0, 0, -1), now); got != "Yesterday" {
		t.Fatalf("en yesterday = %q, want Yesterday", got)
	}
	if got := formatSidebarTimestampAt(zh, now.AddDate(0, 0, -1), now); got != "昨天" {
		t.Fatalf("zh yesterday = %q, want 昨天", got)
	}
	month, year := now.AddDate(0, -1, 0), now.AddDate(-1, 0, 0)
	for _, tt := range []struct{ got, want string }{
		{formatSidebarTimestampAt(en, now, now), en.TimeShort(now)},
		{formatSidebarTimestampAt(zh, month, now), zh.DateMonthDay(month)},
		{formatSidebarTimestampAt(zh, year, now), zh.DateYearMonthDay(year)},
	} {
		if tt.got != tt.want {
			t.Errorf("sidebar timestamp = %q, want %q", tt.got, tt.want)
		}
	}

	if got := en.SettingsStorageUsage("512.0 KB", 1); got != "512.0 KB (1 item)" {
		t.Fatalf("en singular storage usage = %q", got)
	}
	if got := en.SettingsStorageUsage("1.2 MB", 3); got != "1.2 MB (3 items)" {
		t.Fatalf("en plural storage usage = %q", got)
	}
}

func TestStage3LiveSwitchStatusRedactedPreviewAndMembers(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!stage3:example.org")
	now := time.Now()
	st := loggedInStoreForI18nTest()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{
			ID:               rid,
			Name:             "General",
			Abbr:             "GE",
			Preview:          state.MessagePreview{Kind: state.PreviewImage, SenderSelf: true},
			SortingTimestamp: now,
		}
		s.Members[rid] = []state.Member{
			{UserID: "@alice:example.org", DisplayName: "Alice", Abbr: "A", PowerLevel: 100, ColorIndex: 1},
			{UserID: "@bob:example.org", DisplayName: "Bob", Abbr: "B", PowerLevel: 50, ColorIndex: 2},
			{UserID: "@carol:example.org", DisplayName: "Carol", Abbr: "C", PowerLevel: 0, ColorIndex: 3},
		}
		s.MembersRev[rid] = 1
		s.Timelines[rid] = []*state.Message{
			{
				EventID:          "$st1",
				RoomID:           rid,
				Sender:           "@alice:example.org",
				SenderName:       "Alice",
				Timestamp:        now,
				IsStatus:         true,
				StatusKind:       state.StatusMemberKicked,
				StatusTarget:     "@bob:example.org",
				StatusTargetName: "Bob",
			},
			{
				EventID:          "$red1",
				RoomID:           rid,
				Sender:           "@carol:example.org",
				SenderName:       "Carol",
				Timestamp:        now.Add(time.Second),
				IsRedacted:       true,
				RedactedBySender: "@alice:example.org",
				RedactedByName:   "Alice",
			},
			{
				EventID:         "$dec1",
				RoomID:          rid,
				Sender:          "@bob:example.org",
				SenderName:      "Bob",
				Timestamp:       now.Add(2 * time.Second),
				DecryptionError: "unknown session",
			},
		}
		s.TimelineRev[rid] = 1
	})

	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1280, 720), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	app.Advance(0)

	requireTexts(t, app, "You: Photo", "\uFFFC deleted \uFFFC's message", "Unable to decrypt message (unknown session)", "Admins", "￼ kicked ￼")

	// Switch language live to zh-Hans via settings dialog.
	a.openSettingsTab("general")
	app.Advance(0)
	app.Press("id:settings-language-select")
	app.Advance(0)
	app.Press("text:简体中文")
	app.Advance(0)

	requireTexts(t, app, "你：图片", "\uFFFC 删除了 \uFFFC 的消息", "无法解密消息（unknown session）", "管理员", "￼ 将 ￼ 移出了房间")
}

func TestVerificationSASAndCancelLocalized(t *testing.T) {
	t.Parallel()
	t.Run("SAS emojis localized in zh-Hans", func(t *testing.T) {
		st := state.NewStore()
		st.WithLock(func(s *state.Store) {
			s.Account = state.AccountState{
				Initialized: true,
				LoggedIn:    true,
				Verified:    false,
				UserID:      "@alice:example.org",
			}
			s.Verification = state.Verification{
				Phase:      state.VerificationCompare,
				DeviceName: "Phone",
				Emojis: []state.SASEmoji{
					{Emoji: "🐶", Description: "Dog"},
					{Emoji: "👍", Description: "Thumbs Up"},
					{Emoji: "💡", Description: "Light Bulb"},
				},
			}
		})
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))

		requireTexts(t, app, "狗", "点赞", "灯泡")
	})

	t.Run("verification cancel reason localized in zh-Hans", func(t *testing.T) {
		st := state.NewStore()
		st.WithLock(func(s *state.Store) {
			s.Account = state.AccountState{
				Initialized: true,
				LoggedIn:    true,
				Verified:    false,
				UserID:      "@alice:example.org",
			}
			s.Verification = state.Verification{
				Phase:      state.VerificationCancelled,
				CancelKind: state.VerifyCancelMismatch,
			}
		})
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))

		app.Find("text:设备信息不一致，未完成验证。")
	})
}

func TestStage4ChatTimelineAndMenusLocalized(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!stage4-chat:example.org")
	ts := time.Date(2026, time.May, 15, 14, 30, 0, 0, time.Local)
	st := loggedInStoreForI18nTest()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{
			ID:          rid,
			Name:        "General",
			MemberCount: 1,
		}
		s.PinnedMessages[rid] = []state.PinnedMessage{
			{EventID: "$m1", Sender: "@bob:example.org", SenderName: "Bob", Preview: state.MessagePreview{Kind: state.PreviewText, Text: "First pin"}, Timestamp: ts, Resolved: true},
			{EventID: "$m2", Sender: "@carol:example.org", SenderName: "Carol", Preview: state.MessagePreview{Kind: state.PreviewText, Text: "Second pin"}, Timestamp: ts, Resolved: true},
		}
		s.Typing[rid] = []string{"Bob", "Carol"}
		s.Timelines[rid] = []*state.Message{
			{
				EventID:    "$m1",
				RoomID:     rid,
				Sender:     "@bob:example.org",
				SenderName: "Bob",
				Body:       "Hello from Bob",
				Timestamp:  ts,
			},
			{
				EventID:    "$m2",
				RoomID:     rid,
				Sender:     "@carol:example.org",
				SenderName: "Carol",
				Body:       "Second pin",
				Timestamp:  ts.Add(time.Minute),
			},
		}
		s.TimelineRev[rid] = 1
	})

	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1280, 720), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	app.Advance(0)

	enMsgs := locales.In("en")
	zhMsgs := locales.In("zh-Hans")

	requireTexts(t, app, "Bob and Carol are typing...", "Pinned message (1 of 2)")
	app.Find("text:" + enMsgs.TimeShort(ts))

	// Right-click message header timestamp to open message context menu in English.
	a.setDeveloperMode(true)
	a.setShowProperties(true)
	app.Advance(0)
	app.RightClick("text:" + enMsgs.TimeShort(ts))
	app.Advance(0)
	requireTexts(t, app, "Reply", "More")
	app.Hover("label:More")
	app.Advance(0)
	requireTexts(t, app, "Inspect Source")
	app.Key("escape")
	app.Advance(0)
	app.Key("escape")
	app.Advance(0)

	// Switch language live to zh-Hans via settings dialog.
	a.openSettingsTab("general")
	app.Advance(0)
	app.Press("id:settings-language-select")
	app.Advance(0)
	app.Press("text:简体中文")
	app.Advance(0)
	app.Key("escape")
	app.Advance(0)

	requireTexts(t, app, "Bob 和 Carol 正在输入…", "置顶消息（1/2）")
	app.Find("text:" + zhMsgs.TimeShort(ts))

	// Right-click message header timestamp to verify localized context menu.
	app.RightClick("text:" + zhMsgs.TimeShort(ts))
	app.Advance(0)
	requireTexts(t, app, "回复", "更多")
	app.Hover("label:更多")
	app.Advance(0)
	requireTexts(t, app, "审查源码")
}

func TestStage4ModalsAndPanesLocalized(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!stage4-modals:example.org")
	ts := time.Date(2026, time.May, 15, 14, 30, 45, 0, time.Local)
	st := loggedInStoreForI18nTest()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{
			ID:          rid,
			Name:        "Lobby",
			MemberCount: 3,
		}
		s.Members[rid] = []state.Member{
			{UserID: "@alice:example.org", DisplayName: "Alice", PowerLevel: 100},
			{UserID: "@bob:example.org", DisplayName: "Bob", PowerLevel: 50},
			{UserID: "@carol:example.org", DisplayName: "Carol", PowerLevel: 0},
		}
	})

	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1280, 720), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	app.Advance(0)

	requireText := func(want string) {
		t.Helper()
		if !slices.Contains(app.Texts(), want) {
			t.Fatalf("expected %q in rendered texts %v", want, app.Texts())
		}
	}

	// Empty timeline status page + members pane (default wide right pane).
	app.Advance(kit.IndicatorDelay)
	requireText("暂无消息")
	requireText("此房间中的消息会显示在这里。")
	requireText("成员")
	requireText("3 位成员")

	// Attachments pane.
	a.toggleRightPane("attachments")
	waitUntil(t, app, "empty attachments pane", func() bool { return slices.Contains(app.Texts(), "暂无媒体") })
	requireText("附件")
	requireText("媒体")
	requireText("文件")
	requireText("暂无媒体")

	// Global search palette, room-scoped context block.
	a.openRoomMessageSearch(a.selectedRoom.Get())
	app.Advance(0)
	requireText("用户")
	requireText("命令")
	a.globalSearchOpen.Set(false)
	app.Advance(0)

	// Transfers dialog.
	a.downloadsOpen.Set(true)
	app.Advance(0)
	requireText("传输")
	requireText("暂无传输")
	a.downloadsOpen.Set(false)
	app.Advance(0)

	// Global search palette, # room mode -> public rooms action.
	a.openGlobalSearchIn(paletteRooms)
	app.Advance(0)
	requireText("搜索公开房间…")
	a.globalSearchOpen.Set(false)
	app.Advance(0)

	// Pinned Messages dialog (empty).
	a.openPinnedMessages()
	app.Advance(0)
	requireText("置顶消息")
	requireText("此房间暂无置顶消息。")
	a.dismissModal("pinned-messages")
	app.Advance(0)

	// Message Properties dialog.
	a.openMessageProperties(&state.Message{
		EventID:    "$evt1",
		RoomID:     rid,
		Sender:     "@bob:example.org",
		SenderName: "Bob",
		Body:       "Hello",
		Timestamp:  ts,
	})
	app.Advance(0)
	requireText("消息属性")
	requireText("事件 ID")
	requireText("房间 ID")
	requireText("发送者")
	requireText("时间戳")
	requireText("事件源码")
}

func TestStage4FormatHelpersLocalized(t *testing.T) {
	t.Parallel()
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	// Plurals: new messages & room updates.
	if got := en.ChatNewMessages(1); got != "1 new message" {
		t.Fatalf("en 1 new msg = %q", got)
	}
	if got := en.ChatNewMessages(4); got != "4 new messages" {
		t.Fatalf("en 4 new msgs = %q", got)
	}
	if got := en.MsgRoomUpdates(1); got != "1 room update" {
		t.Fatalf("en 1 room update = %q", got)
	}

	// Device trust state labels.
	trustCases := []struct {
		state id.TrustState
		en    string
	}{
		{id.TrustStateVerified, "Verified"},
		{id.TrustStateCrossSignedVerified, "Verified"},
		{id.TrustStateCrossSignedTOFU, "Trusted (TOFU)"},
		{id.TrustStateCrossSignedUntrusted, "Key changed"},
		{id.TrustStateBlacklisted, "Blocked"},
		{id.TrustStateUnset, "Unverified"},
	}
	for _, tc := range trustCases {
		if got := format.TrustStateLabel(en, tc.state); got != tc.en {
			t.Fatalf("en trust(%v) = %q, want %q", tc.state, got, tc.en)
		}
	}

	// Link hover & open labels.
	if got := formatLinkHoverTooltip(zh, "https://example.org/docs"); got != "打开 example.org\nhttps://example.org/docs" {
		t.Fatalf("zh link tooltip = %q", got)
	}
	if got := formatLinkMenuOpenLabel(zh, "https://example.org"); got != "打开 https://example.org" {
		t.Fatalf("zh link menu label = %q", got)
	}

	// Attachment title & meta fallbacks.
	audioMsg := &state.Message{MsgType: string(event.MsgAudio)}
	if got := attachmentTitle(zh, audioMsg); got != "音频" {
		t.Fatalf("zh audio title = %q", got)
	}
	if got := attachmentMeta(zh, audioMsg); got != "音频文件" {
		t.Fatalf("zh audio meta = %q", got)
	}
}

func TestStage5PickerRecentAndFilterLocalized(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!stage5-picker:example.org")
	st := loggedInStoreForI18nTest()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Picker"}
	})
	prefs := config.DefaultPreferences()
	prefs.RecentStickers = []config.RecentCustomItem{
		{Shortcode: "wave", URL: "mxc://example.org/wave", PackName: "Cats"},
	}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, prefs), st)
	a.SetInitialRoom(rid)
	serviceFor(a).GetStickerPacksFn = withoutContext(func(id.RoomID) []state.CustomEmojiPack {
		return []state.CustomEmojiPack{
			{
				ID:   "cats",
				Name: "Cats",
				Emojis: []state.CustomEmoji{
					{Shortcode: "wave", URL: "mxc://example.org/wave"},
				},
			},
		}
	})
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1100, 680), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	app.Advance(0)

	app.Press("id:composer-emoji-button")
	app.Advance(0)
	app.Press("id:emoji-picker-tab-sticker")
	app.Advance(0)

	// Only a single localized sticker search input should exist, plus localized Recent header.
	if inputs := app.Query("label:搜索贴纸"); len(inputs) != 1 {
		t.Fatalf("expected 1 localized sticker search input, got %d", len(inputs))
	}
	if !slices.Contains(app.Texts(), "最近使用") {
		t.Fatalf("expected localized Recent section header in %v", app.Texts())
	}
	app.Type("label:搜索贴纸", "wave")
	app.Advance(0)
	if clears := app.Query("label:清除筛选"); len(clears) != 1 {
		t.Fatalf("expected localized Clear filter button, got %d", len(clears))
	}
}

func TestStage5PseudoLocaleAndNarrowLayout(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!stage5-pseudo:example.org")
	ts := time.Date(2026, time.May, 15, 14, 30, 0, 0, time.Local)
	st := loggedInStoreForI18nTest()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{ID: rid, Name: "General", MemberCount: 2}
		s.Members[rid] = []state.Member{
			{UserID: "@alice:example.org", DisplayName: "Alice", PowerLevel: 100},
			{UserID: "@bob:example.org", DisplayName: "Bob", PowerLevel: 0},
		}
		s.Typing[rid] = []string{"Bob"}
		s.Timelines[rid] = []*state.Message{
			{
				EventID:    "$m1",
				RoomID:     rid,
				Sender:     "@bob:example.org",
				SenderName: "Bob",
				Body:       "Hello from Bob",
				Timestamp:  ts,
			},
		}
		s.TimelineRev[rid] = 1
	})

	// 1. Wide en-XA pseudolocale check across main workspace and dialogs.
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1280, 720), nsgotest.Environment(core.Environment{Locale: "en-XA"}))
	app.Advance(0)

	pseudo := locales.In("en-XA")
	requireText := func(want string) {
		t.Helper()
		if !slices.Contains(app.Texts(), want) {
			t.Fatalf("expected en-XA text %q in %v", want, app.Texts())
		}
	}
	requireText(pseudo.SpaceHome())
	requireText(pseudo.ChatTypingOne("Bob"))
	requireText(pseudo.MembersTitle())
	requireText(pseudo.MembersCount(2))

	// Settings dialog under en-XA.
	a.openSettingsTab("general")
	app.Advance(0)
	requireText(pseudo.SettingsTabGeneral())
	requireText(pseudo.Language())
	a.openSettingsTab("interface")
	app.Advance(0)
	requireText(pseudo.SettingsTabInterface())
	requireText(pseudo.AppearanceMode())
	requireText(pseudo.AppearanceSystem())
	requireText(pseudo.AppearanceColorScheme())
	requireText(pseudo.AppearanceAccent())
	app.Key("escape")
	app.Advance(0)

	// Global search dialog under en-XA.
	a.openGlobalSearchIn(paletteRooms)
	app.Advance(0)
	requireText(pseudo.GlobalSearchPublicRoomsAction())
	a.globalSearchOpen.Set(false)
	app.Advance(0)

	// 2. Narrow compact widths (<720pt) in both zh-Hans and en-XA.
	for _, tc := range []struct {
		locale string
		w, h   core.Points
	}{
		{"zh-Hans", 420, 720},
		{"en-XA", 420, 720},
		{"zh-Hans", 700, 600},
		{"en-XA", 700, 600},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			na := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
			napp := nsgotest.Start(t, na.Root, nsgotest.Size(tc.w, tc.h), nsgotest.Environment(core.Environment{Locale: tc.locale}))
			na.activePane.Set(paneChat)
			napp.Advance(0)
			composer := napp.Find("id:chat-composer").WindowFrame()
			if composer.Size.Width <= 0 || composer.Origin.X+composer.Size.Width > tc.w+1 {
				t.Fatalf("composer overflow at %.0fx%.0f (%s): %+v", tc.w, tc.h, tc.locale, composer)
			}
			na.openSettingsTab("general")
			settleMobileFullScreenDialog(t, napp)
			if len(napp.Query("id:settings-language-select")) == 0 {
				napp.Press("text:" + locales.In(tc.locale).SettingsTabGeneral())
				settleMobileFullScreenDialog(t, napp)
			}
			langBtn := napp.Find("id:settings-language-select").WindowFrame()
			if langBtn.Size.Width <= 0 || langBtn.Origin.X+langBtn.Size.Width > tc.w+1 {
				t.Fatalf("language picker overflow at %.0fx%.0f (%s): %+v", tc.w, tc.h, tc.locale, langBtn)
			}
		})
	}
}

// TestPseudoLocaleCoversInvitesAndNotificationSettings renders the invite
// and notification screens in en-XA and fails on any visible text that did
// not come from the catalog or the fixture data.
func TestPseudoLocaleCoversInvitesAndNotificationSettings(t *testing.T) {
	t.Parallel()
	now := time.Now()
	const (
		joined   = id.RoomID("!joined:example.org")
		roomInv  = id.RoomID("!inv:example.org")
		spaceInv = id.RoomID("!space:example.org")
	)
	st := loggedInStoreForI18nTest()
	st.WithLock(func(s *state.Store) {
		s.Rooms[joined] = &state.Room{ID: joined, Name: "General", SortingTimestamp: now}
		s.Invites[roomInv] = state.Invite{
			RoomID: roomInv, Name: "Book Club", Abbr: "B",
			Inviter: "@bob:example.org", InviterName: "Bob", ReceivedAt: now,
		}
		s.Invites[spaceInv] = state.Invite{
			RoomID: spaceInv, Name: "Guild", Abbr: "G", IsSpace: true,
			Inviter: "@carol:example.org", InviterName: "Carol", ReceivedAt: now,
		}
		s.RebuildSpacesLocked()
	})
	fixture := map[string]bool{
		"General": true, "Book Club": true, "Guild": true, "Bob": true, "Carol": true, "Alice": true,
		"B": true, "G": true, "A": true, "#": true, "example.org": true,
		// Theme names are product names and stay untranslated.
		"Catppuccin": true, "Catppuccin Latte": true, "Catppuccin Frappé": true, "Catppuccin Macchiato": true, "Catppuccin Mocha": true, "Frappé": true, "Macchiato": true, "Mocha": true, "Rosé Pine": true, "Rosé Pine Dawn": true, "Main": true, "Moon": true, "Tokyo Night": true, "Tokyo Night Day": true, "Night": true, "Storm": true, "Dracula": true, "Alucard": true, "Nord": true, "Gruvbox": true, "Everforest": true,
		"Graphite": true, "Graphite Light": true,
		// About page handles, project names, and avatar initials stay untranslated.
		"AGPL-3.0-or-later": true, aboutDiscussionsAlias: true,
		"Moraxyc": true, "Aleksanaa": true, "nsgo-dev": true, "oneo-me": true, "houko": true, "gomuks": true, "mautrix": true, "TelegramMessenger": true, "Sable": true, "Fractal": true, "Element": true,
		"M": true, "N": true, "O": true, "H": true, "T": true, "S": true, "F": true, "E": true,
		// Log level names match the --log-level values and stay untranslated.
		"trace": true, "debug": true, "info": true, "warn": true, "error": true,
	}
	// The version is data: development builds show VERSION's "canary".
	fixture[crychic.Version] = true
	if crychic.Commit != "" {
		fixture[crychic.Commit] = true
	}
	byteSize := regexp.MustCompile(`^\d+(\.\d+)? (B|KB|MB|GB)$`)
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(joined)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1280, 760), nsgotest.Environment(core.Environment{Locale: "en-XA"}))
	app.Advance(0)

	audit := func(screen string) {
		t.Helper()
		for _, s := range app.Texts() {
			s = strings.TrimSpace(s)
			if s == "" || fixture[s] || byteSize.MatchString(s) || strings.HasPrefix(s, "[") || strings.HasPrefix(s, "@") || strings.HasPrefix(s, "!") {
				continue
			}
			if strings.IndexFunc(s, func(r rune) bool { return r < 0x80 && (r|0x20) >= 'a' && (r|0x20) <= 'z' }) < 0 {
				continue
			}
			t.Errorf("%s: text %q is not from the catalog", screen, s)
		}
	}

	audit("sidebar with invites")

	a.selectInvite(roomInv)
	app.Advance(0)
	audit("invite preview")

	a.openBlockInviter(roomInv)
	app.Advance(0)
	audit("decline and block dialog")
	a.dismissModal("block-inviter")
	a.selectedInvite.Set("")
	app.Advance(0)

	for _, tab := range []string{"profile", "general", "interface", "translation", "transcription", "account", "devices", "stickers", "notifications", "privacy", "storage", "development", "about"} {
		a.openSettingsTab(tab)
		app.Advance(0)
		audit("settings " + tab)
	}
	a.settingsOpen.Set(false)
	app.Advance(0)

	a.detailsData.Set(&mxmodel.RoomDetails{ID: joined, Name: "General"})
	a.detailsRoom.Set(joined)
	app.Advance(0)
	audit("room details")
}

func TestAuthCallbackCopyLocalized(t *testing.T) {
	t.Parallel()
	zh := login.CallbackCopy("zh-Hans", "")
	if zh.Lang != "zh-Hans" || zh.SignedInTitle != "已登录" || zh.Success == "" {
		t.Fatalf("explicit zh-Hans copy mismatch: %+v", zh)
	}
	fallback := login.CallbackCopy("", "zh-CN")
	if fallback.Lang != "zh-Hans" || fallback.FailedTitle != "登录失败" || fallback.StateMismatch == "" {
		t.Fatalf("Accept-Language fallback copy mismatch: %+v", fallback)
	}
}
