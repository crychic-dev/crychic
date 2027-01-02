// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/ui/timezone"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestUserDetailsDialogTimeZoneDisplay(t *testing.T) {
	t.Parallel()
	fixedNow := time.Date(2026, time.June, 15, 10, 30, 0, 0, time.UTC)
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.nowFn = func() time.Time { return fixedNow }

	ready := make(chan struct{})
	serviceFor(a).GetUserProfileFn = func(_ context.Context, userID id.UserID, _ id.RoomID) (mxmodel.UserProfile, error) {
		switch userID {
		case "@bob:example.org":
			defer close(ready)
			return mxmodel.UserProfile{TimeZone: "Asia/Tokyo"}, nil
		case "@invalid:example.org":
			return mxmodel.UserProfile{TimeZone: "Mars/Olympus"}, nil
		default:
			return mxmodel.UserProfile{}, nil
		}
	}

	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))

	// Open user details for Bob; async fetch delivers Asia/Tokyo.
	a.userDetailsData.Set(&mxmodel.UserDetails{
		UserID:      "@bob:example.org",
		DisplayName: "Bob",
		Abbr:        "B",
	})
	a.userDetailsID.Set("@bob:example.org")
	app.Advance(0)
	select {
	case <-ready:
	case <-time.After(uiWaitLimit):
		t.Fatal("timed out waiting for async GetUserProfile")
	}
	// Drain posted UI update.
	waitUntil(t, app, "local time shown", func() bool { return app.Exists("id:user-details-local-time") })
	app.Find("text:Asia/Tokyo (UTC+9)")
	app.Find("id:user-details-local-time")

	// Invalid m.tz is ignored cleanly without rendering Local Time.
	a.userDetailsData.Set(&mxmodel.UserDetails{
		UserID:      "@invalid:example.org",
		DisplayName: "Invalid",
		Abbr:        "I",
		TimeZone:    "Mars/Olympus",
	})
	a.userDetailsID.Set("@invalid:example.org")
	for range 5 {
		app.Advance(10 * time.Millisecond)
	}
	if len(app.Query("id:user-details-local-time")) != 0 {
		t.Fatal("expected invalid time zone to be ignored")
	}
	if slices.Contains(app.Texts(), "Local Time") {
		t.Fatalf("unexpected Local Time label for invalid timezone in %v", app.Texts())
	}
}

func TestAccountSettingsTimeZoneCapabilitiesAndEditFlow(t *testing.T) {
	t.Parallel()
	fixedNow := time.Date(2026, time.June, 15, 10, 30, 0, 0, time.UTC)

	// 1. Server does not support setting m.tz -> no input shown.
	t.Run("hidden when capability disabled", func(t *testing.T) {
		st := loggedInStoreForI18nTest()
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		a.nowFn = func() time.Time { return fixedNow }
		serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
			return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetTimeZone: false}
		}
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
		a.openSettingsTab("profile")
		app.Advance(0)
		if len(app.Query("id:settings-timezone-input")) != 0 {
			t.Fatal("expected timezone input hidden when CanSetTimeZone is false")
		}
	})

	// 1b. Read-only display when capability is disabled but account already has a valid m.tz.
	t.Run("read-only when capability disabled with existing timezone", func(t *testing.T) {
		st := loggedInStoreForI18nTest()
		st.WithLock(func(s *state.Store) { s.Account.TimeZone = "Asia/Tokyo" })
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		a.nowFn = func() time.Time { return fixedNow }
		serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
			return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetTimeZone: false}
		}
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
		a.openSettingsTab("profile")
		app.Advance(0)
		if len(app.Query("id:settings-timezone-input")) != 0 {
			t.Fatal("expected timezone input hidden when CanSetTimeZone is false")
		}
		app.Find("text:Asia/Tokyo (UTC+9)")
	})

	// 2. Server supports setting m.tz: validation, zero layout shift, save, system TZ, clear, unsupported error.
	t.Run("editable flow", func(t *testing.T) {
		st := loggedInStoreForI18nTest()
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		a.nowFn = func() time.Time { return fixedNow }
		a.detectSystemTimeZoneFn = func() string { return "Europe/Berlin" }
		serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
			return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetTimeZone: true}
		}

		var mu sync.Mutex
		var saved []string
		var nextErr error
		doneCh := make(chan string, 4)
		serviceFor(a).SetOwnTimeZoneFn = func(_ context.Context, tz string) error {
			mu.Lock()
			err := nextErr
			if err == nil {
				saved = append(saved, tz)
			}
			mu.Unlock()
			if err == nil {
				st.WithLock(func(s *state.Store) { s.Account.TimeZone = tz })
				a.NotifyStateChanged()
			}
			doneCh <- tz
			return err
		}

		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
		a.openSettingsTab("profile")
		app.Advance(time.Second)

		app.Find("id:settings-timezone-input")
		belowBefore := app.Find("text:Presence").WindowFrame()

		// Enter invalid time zone and submit -> inline error, no server call, zero layout shift.
		app.Type("id:settings-timezone-input", "Not/Valid")
		app.Key("enter")
		app.Advance(0)
		app.Find("id:settings-timezone-error")
		belowAfterErr := app.Find("text:Presence").WindowFrame()
		if belowBefore.Origin.Y != belowAfterErr.Origin.Y {
			t.Fatalf("layout shifted when inline timezone error appeared: before=%.1f after=%.1f", belowBefore.Origin.Y, belowAfterErr.Origin.Y)
		}
		assertTimeZoneStatusInline(t, app, "id:settings-timezone-error")
		select {
		case tz := <-doneCh:
			t.Fatalf("invalid timezone should not call server, got %q", tz)
		default:
		}

		// Click Use system time zone (Europe/Berlin) -> saves Europe/Berlin.
		app.Press("label:Use system time zone (Europe/Berlin)")
		select {
		case got := <-doneCh:
			if got != "Europe/Berlin" {
				t.Fatalf("system timezone save = %q, want Europe/Berlin", got)
			}
		case <-time.After(uiWaitLimit):
			t.Fatal("timed out waiting for system timezone save")
		}
		waitUntil(t, app, "time zone saved", func() bool { return a.toastText.Get() == locales.In("en").SettingsTimeZoneUpdated() })
		assertTimeZoneStatusInline(t, app, "id:settings-timezone-preview")
		if got := app.Find("id:settings-timezone-preview").Text; !strings.Contains(got, " (UTC+") {
			t.Fatalf("preview = %q, want time and UTC offset", got)
		}

		// Clear time zone -> calls server with empty string.
		app.Press("label:Clear time zone")
		select {
		case got := <-doneCh:
			if got != "" {
				t.Fatalf("clear timezone = %q, want empty", got)
			}
		case <-time.After(uiWaitLimit):
			t.Fatal("timed out waiting for clear timezone")
		}
		waitUntil(t, app, "time zone cleared", func() bool { return a.toastText.Get() == locales.In("en").SettingsTimeZoneCleared() })

		// Unsupported homeserver error surfaces gracefully inline.
		mu.Lock()
		nextErr = mxmodel.ErrTimeZoneUnsupported
		mu.Unlock()
		app.Press("label:Use system time zone (Europe/Berlin)")
		select {
		case <-doneCh:
		case <-time.After(uiWaitLimit):
			t.Fatal("timed out waiting for unsupported error")
		}
		waitUntil(t, app, "time zone error", func() bool { return app.Exists("id:settings-timezone-error") })
		app.Find("text:Your homeserver does not support profile time zones")
		assertTimeZoneStatusInline(t, app, "id:settings-timezone-error")
	})
}

// assertTimeZoneStatusInline checks that the status text sits on the input's
// line inside the fixed-width slot, so swapping preview and error keeps the input width.
func assertTimeZoneStatusInline(t *testing.T, app *nsgotest.App, selector string) {
	t.Helper()
	input := app.Find("id:settings-timezone-input").WindowFrame()
	slotView := app.Find("id:settings-timezone-status")
	if w := slotView.Frame.Size.Width; w != timezone.StatusWidth {
		t.Fatalf("timezone status slot width = %.1f, want %d", w, timezone.StatusWidth)
	}
	slot := slotView.WindowFrame()
	status := app.Find(selector).WindowFrame()
	if status.Origin.X < slot.Origin.X || status.Origin.X+status.Size.Width > slot.Origin.X+slot.Size.Width+0.5 {
		t.Fatalf("%s outside the status slot: status=%+v slot=%+v", selector, status, slot)
	}
	mid := status.Origin.Y + status.Size.Height/2
	if mid < input.Origin.Y || mid > input.Origin.Y+input.Size.Height {
		t.Fatalf("%s not on the input line: status=%+v input=%+v", selector, status, input)
	}
	if status.Origin.X < input.Origin.X+input.Size.Width {
		t.Fatalf("%s overlaps the input: status=%+v input=%+v", selector, status, input)
	}
}

func TestSettingsProfileInputKeepsFocusAcrossStateUpdates(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
		return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetTimeZone: true}
	}
	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680))
	a.openSettingsTab("profile")
	app.Advance(0)

	app.Press("id:settings-timezone-input")
	app.Advance(0)
	if !app.Find("id:settings-timezone-input").Focused {
		t.Fatal("expected timezone input focused after press")
	}
	app.Type("id:settings-timezone-input", "Asia/")
	app.Advance(0)

	// Unrelated background sync events bump a.rev; the profile page must not
	// remount or drop input focus.
	a.NotifyStateChanged()
	app.Advance(0)

	got := app.Find("id:settings-timezone-input")
	if !got.Focused {
		t.Fatal("timezone input lost focus after NotifyStateChanged")
	}
	if got.Text != "Asia/" {
		t.Fatalf("timezone input text = %q, want %q", got.Text, "Asia/")
	}
}

func TestSettingsTimeZoneAutocomplete(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.nowFn = func() time.Time { return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC) }
	serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
		return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetTimeZone: true}
	}
	var saved []string
	serviceFor(a).SetOwnTimeZoneFn = func(_ context.Context, tz string) error {
		saved = append(saved, tz)
		return nil
	}
	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680))
	a.openSettingsTab("profile")
	app.Advance(0)

	// Typing a partial city opens the completion overlay with matching options.
	app.Type("id:settings-timezone-input", "tok")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest")
	app.Find("id:settings-timezone-suggest >> text:Asia/Tokyo")
	app.Find("id:settings-timezone-suggest >> text:UTC+9")

	// Enter accepts the highlighted completion without submitting yet, and closes the popup.
	app.Key("enter")
	app.Advance(0)
	if len(app.Query("id:settings-timezone-suggest")) > 0 {
		t.Fatal("expected completion popup closed after accepting option")
	}
	got := app.Find("id:settings-timezone-input")
	if got.Text != "Asia/Tokyo" {
		t.Fatalf("input text after Enter = %q, want Asia/Tokyo", got.Text)
	}
	if !got.Focused {
		t.Fatal("expected input to remain focused after accepting completion")
	}
	if len(saved) != 0 {
		t.Fatalf("accepting completion should not submit yet, got saves=%v", saved)
	}

	// Escape dismisses the popup without closing the settings dialog.
	app.Key("ctrl+a")
	app.Type("id:settings-timezone-input", "asia/s")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest")
	app.Key("escape")
	app.Advance(0)
	if len(app.Query("id:settings-timezone-suggest")) > 0 {
		t.Fatal("expected completion popup dismissed on Escape")
	}
	if !a.settingsOpen.Get() {
		t.Fatal("Escape dismissing completion popup should not close settings dialog")
	}

	// Clicking an option fills the input and dismisses the popup.
	app.Key("ctrl+a")
	app.Type("id:settings-timezone-input", "new york")
	app.Advance(0)
	app.Press("id:settings-timezone-suggest >> role:option America/New_York")
	app.Advance(0)
	if got := app.Find("id:settings-timezone-input").Text; got != "America/New_York" {
		t.Fatalf("input text after click = %q, want America/New_York", got)
	}
	if len(app.Query("id:settings-timezone-suggest")) > 0 {
		t.Fatal("expected completion popup closed after clicking option")
	}
}

func TestSettingsTimeZoneComboboxBrowseAndFoolproofing(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.nowFn = func() time.Time { return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC) }
	a.detectSystemTimeZoneFn = func() string { return "Europe/Berlin" }
	serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
		return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetTimeZone: true}
	}
	var saved []string
	serviceFor(a).SetOwnTimeZoneFn = func(_ context.Context, tz string) error {
		saved = append(saved, tz)
		st.WithLock(func(s *state.Store) { s.Account.TimeZone = tz })
		a.NotifyStateChanged()
		return nil
	}

	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	a.openSettingsTab("profile")
	app.Advance(0)

	// 1. Toggle button opens browse menu with region tabs and system TZ pinned first.
	app.Press("id:settings-timezone-menu-toggle")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest")
	app.Find("id:settings-timezone-regions")
	app.Find("id:settings-timezone-browse-list")
	app.Find("id:settings-timezone-suggest >> role:option Europe/Berlin")

	// Switching region tab to Asia shows Asian zones; clicking one fills input and closes menu.
	app.Press("id:settings-timezone-region-Asia")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest >> role:option Asia/Aden")

	// Pressing toggle again closes the open menu cleanly.
	app.Press("id:settings-timezone-menu-toggle")
	app.Advance(0)
	if len(app.Query("id:settings-timezone-suggest")) > 0 {
		t.Fatal("expected browse menu closed after pressing toggle again")
	}

	// 2. Typing "Beijing" suggests Asia/Shanghai with the Beijing easter egg in zh-Hans.
	app.Type("id:settings-timezone-input", "Beijing")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest >> role:option Asia/Shanghai")
	app.Find("id:settings-timezone-suggest >> text:京爷您吉祥！IANA 规范时区请用 Asia/Shanghai。")

	// Dismissing menu and directly clicking Save on "Beijing" does not send network request,
	// shows inline error with zero layout shift, and reopens the suggestion menu.
	belowBefore := app.Find("text:在线状态").WindowFrame()
	app.Key("escape")
	app.Advance(0)
	if len(app.Query("id:settings-timezone-suggest")) > 0 {
		t.Fatal("expected popup dismissed on Escape")
	}
	app.Press("label:保存时区")
	app.Advance(0)
	if len(saved) != 0 {
		t.Fatalf("submitting Beijing should not save without confirmation, got %v", saved)
	}
	app.Find("id:settings-timezone-error")
	app.Find("id:settings-timezone-suggest >> role:option Asia/Shanghai")
	belowAfter := app.Find("text:在线状态").WindowFrame()
	if belowBefore.Origin.Y != belowAfter.Origin.Y {
		t.Fatalf("layout shifted on Beijing submit error: before=%.1f after=%.1f", belowBefore.Origin.Y, belowAfter.Origin.Y)
	}

	// Pressing Enter accepts Asia/Shanghai into the input and clears the error.
	app.Key("enter")
	app.Advance(0)
	if got := app.Find("id:settings-timezone-input").Text; got != "Asia/Shanghai" {
		t.Fatalf("input after accepting Beijing suggestion = %q, want Asia/Shanghai", got)
	}
	if len(app.Query("id:settings-timezone-error")) > 0 {
		t.Fatal("expected error cleared after accepting suggestion")
	}

	// 3. Lowercase canonical input ("asia/tokyo") keeps completion open for case canonicalization.
	app.Key("ctrl+a")
	app.Type("id:settings-timezone-input", "asia/tokyo")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest >> role:option Asia/Tokyo")

	// 4. Mars shows empty-state banter with no selectable option; Escape closes it.
	app.Key("ctrl+a")
	app.Type("id:settings-timezone-input", "Mars")
	app.Advance(0)
	app.Find("id:settings-timezone-empty-note")
	app.Find("id:settings-timezone-suggest >> text:火星时间还没接入联邦，先选个地球时区吧。")
	app.Key("escape")
	app.Advance(0)
	if len(app.Query("id:settings-timezone-suggest")) > 0 {
		t.Fatal("expected Mars note closed on Escape")
	}

	// 5. Crychic easter egg suggests Asia/Tokyo.
	app.Key("ctrl+a")
	app.Type("id:settings-timezone-input", "Crychic")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest >> role:option Asia/Tokyo")
	app.Find("id:settings-timezone-suggest >> text:一辈子组乐队的时区（东京）。")

	// 6. Etc/GMT+8 lifts the shared POSIX sign warning once above the options
	// instead of repeating it on every row, and shows both UTC-8 and UTC+8 options.
	app.Key("ctrl+a")
	app.Type("id:settings-timezone-input", "Etc/GMT+8")
	app.Advance(0)
	banner := app.Find("id:settings-timezone-banner-note")
	if banner.Text != "POSIX 符号是反的，Etc/GMT+8 实际是 UTC-8。" {
		t.Fatalf("Etc/GMT+8 banner = %q", banner.Text)
	}
	if got := len(app.Query("id:settings-timezone-suggest >> text:POSIX 符号是反的，Etc/GMT+8 实际是 UTC-8。")); got != 1 {
		t.Fatalf("expected shared POSIX warning rendered once, got %d", got)
	}
	app.Find("id:settings-timezone-suggest >> role:option America/Los_Angeles")
	app.Find("id:settings-timezone-suggest >> role:option Asia/Shanghai")

	// 7. Ambiguous CST lists all three regional candidates with full names.
	app.Key("ctrl+a")
	app.Type("id:settings-timezone-input", "CST")
	app.Advance(0)
	app.Find("id:settings-timezone-suggest >> role:option Asia/Shanghai")
	app.Find("id:settings-timezone-suggest >> role:option America/Chicago")
	app.Find("id:settings-timezone-suggest >> role:option America/Havana")

	// 8. Pressing outside the popup and anchor row dismisses the menu.
	app.Press("text:在线状态")
	app.Advance(0)
	if len(app.Query("id:settings-timezone-suggest")) > 0 {
		t.Fatal("expected popup closed after pressing outside")
	}
}

func TestSettingsTimeZoneComboboxNarrowViewport(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.nowFn = func() time.Time { return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC) }
	a.detectSystemTimeZoneFn = func() string { return "Europe/Berlin" }
	serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
		return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetTimeZone: true}
	}

	app := nsgotest.Start(t, a.Root, nsgotest.Size(380, 700), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	a.openSettingsTab("profile")
	app.Advance(0)

	// Narrow viewport omits inline system-TZ button to preserve input width,
	// while keeping it pinned inside the combobox browse menu.
	if len(app.Query("label:Use system time zone (Europe/Berlin)")) != 0 {
		t.Fatal("expected inline system timezone button omitted on narrow viewport")
	}
	app.Press("id:settings-timezone-menu-toggle")
	app.Advance(0)
	popup := app.Find("id:settings-timezone-suggest")
	if popup.Frame.Size.Width > 380-24+0.5 {
		t.Fatalf("narrow popup width = %.1f, exceeds clamped viewport width", popup.Frame.Size.Width)
	}
	app.Find("id:settings-timezone-suggest >> role:option Europe/Berlin")
}
