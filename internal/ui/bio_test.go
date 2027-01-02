// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/mxrich"
	"crychic/internal/state"
)

func TestUserDetailsDialogBioDisplay(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)

	ready := make(chan struct{})
	serviceFor(a).GetUserProfileFn = func(_ context.Context, userID id.UserID, _ id.RoomID) (mxmodel.UserProfile, error) {
		switch userID {
		case "@bob:example.org":
			defer close(ready)
			return mxmodel.UserProfile{Bio: mxmodel.UserBio{
				HTML:      "<p>Hello <b>Matrix</b></p>",
				PlainText: "Hello Matrix",
			}}, nil
		default:
			return mxmodel.UserProfile{}, nil
		}
	}

	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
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
	waitUntil(t, app, "bio shown", func() bool { return app.Exists("id:user-details-bio") })
	app.Find("id:user-details-bio")
	requireTexts(t, app, "Hello Matrix")

	// Switching to a user with an empty bio hides the bio row.
	a.userDetailsData.Set(&mxmodel.UserDetails{
		UserID:      "@empty:example.org",
		DisplayName: "Empty",
		Abbr:        "E",
	})
	a.userDetailsID.Set("@empty:example.org")
	waitUntil(t, app, "bio row hidden for empty bio", func() bool { return !app.Exists("id:user-details-bio") })
}

func TestUserDetailsProfileUnavailableNotice(t *testing.T) {
	t.Parallel()
	st := loggedInStoreForI18nTest()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	serviceFor(a).GetUserProfileFn = func(context.Context, id.UserID, id.RoomID) (mxmodel.UserProfile, error) {
		return mxmodel.UserProfile{}, errors.New("M_NOT_FOUND")
	}

	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))

	// Unknown user with no local profile shows the muted Profile unavailable note.
	a.userDetailsData.Set(&mxmodel.UserDetails{
		UserID:      "@ghost:dead.invalid",
		DisplayName: "@ghost:dead.invalid",
		Abbr:        "G",
	})
	a.userDetailsID.Set("@ghost:dead.invalid")
	waitUntil(t, app, "profile unavailable note shown", func() bool {
		return app.Exists("id:user-details-profile-unavailable")
	})
	requireTexts(t, app, "Profile unavailable")

	// Known room member with local profile hides the note even if remote profile lookup fails.
	a.userDetailsData.Set(&mxmodel.UserDetails{
		UserID:      "@bob:example.org",
		DisplayName: "Bob",
		Abbr:        "B",
		InRoom:      true,
	})
	a.userDetailsID.Set("@bob:example.org")
	app.Settle()
	if app.Exists("id:user-details-profile-unavailable") {
		t.Fatal("expected Profile unavailable hidden for known room member")
	}
}

func TestAccountSettingsBioCapabilitiesAndEditFlow(t *testing.T) {
	t.Parallel()
	t.Run("hidden when capability disabled", func(t *testing.T) {
		st := loggedInStoreForI18nTest()
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
			return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetBio: false}
		}
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
		a.openSettingsTab("profile")
		app.Advance(0)
		if len(app.Query("id:settings-bio-input")) != 0 {
			t.Fatal("expected bio input hidden when CanSetBio is false")
		}
	})

	t.Run("read-only when capability disabled with existing bio", func(t *testing.T) {
		st := loggedInStoreForI18nTest()
		st.WithLock(func(s *state.Store) { s.Account.Bio = "Read-only bio text" })
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
			return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetBio: false}
		}
		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
		a.openSettingsTab("profile")
		app.Advance(0)
		if len(app.Query("id:settings-bio-input")) != 0 {
			t.Fatal("expected bio input hidden when CanSetBio is false")
		}
		app.Find("text:Read-only bio text")
	})

	t.Run("editable flow and zero layout shift on error", func(t *testing.T) {
		st := loggedInStoreForI18nTest()
		a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
		serviceFor(a).ServerCapabilitiesFn = func() mxmodel.ServerCapabilities {
			return mxmodel.ServerCapabilities{Loaded: true, CanSetDisplayName: true, CanSetAvatar: true, CanSetBio: true}
		}

		var mu sync.Mutex
		var nextErr error
		doneCh := make(chan string, 4)
		serviceFor(a).SetOwnBioFn = func(_ context.Context, bio mxrich.Draft) error {
			mu.Lock()
			err := nextErr
			mu.Unlock()
			md := bio.MarkdownText()
			if err == nil {
				st.WithLock(func(s *state.Store) { s.Account.Bio = md })
				a.NotifyStateChanged()
			}
			doneCh <- md
			return err
		}

		app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
		a.openSettingsTab("profile")
		app.Advance(0)

		app.Find("id:settings-bio-input")

		app.Type("id:settings-bio-input", "Building Crychic")
		app.Advance(0)
		app.Press("label:Save bio")
		select {
		case got := <-doneCh:
			if got != "Building Crychic" {
				t.Fatalf("saved bio = %q, want %q", got, "Building Crychic")
			}
		case <-time.After(uiWaitLimit):
			t.Fatal("timed out waiting for save bio")
		}
		waitUntil(t, app, "bio saved", func() bool { return a.toastText.Get() == "Bio updated" })
		if got := a.toastText.Get(); got != "Bio updated" {
			t.Fatalf("save toast = %q, want Bio updated", got)
		}

		// Clear bio sends empty string.
		app.Press("label:Clear bio")
		select {
		case got := <-doneCh:
			if got != "" {
				t.Fatalf("clear bio = %q, want empty", got)
			}
		case <-time.After(uiWaitLimit):
			t.Fatal("timed out waiting for clear bio")
		}
		waitUntil(t, app, "bio cleared", func() bool { return a.toastText.Get() == "Bio cleared" })

		// Unsupported homeserver error displays inline without shifting layout.
		mu.Lock()
		nextErr = mxmodel.ErrBioUnsupported
		mu.Unlock()
		app.Type("id:settings-bio-input", "Retry bio")
		app.Advance(0)
		belowBeforeErr := app.Find("text:Presence").WindowFrame()
		app.Press("label:Save bio")
		select {
		case <-doneCh:
		case <-time.After(uiWaitLimit):
			t.Fatal("timed out waiting for unsupported bio error")
		}
		waitUntil(t, app, "bio error", func() bool { return app.Exists("id:settings-bio-error") })
		if got := app.Find("id:settings-bio-error").Text; !strings.Contains(got, "does not support profile bios") {
			t.Fatalf("bio error text = %q", got)
		}
		belowAfterErr := app.Find("text:Presence").WindowFrame()
		if belowBeforeErr.Origin.Y != belowAfterErr.Origin.Y {
			t.Fatalf("layout shifted when bio error appeared: before=%.1f after=%.1f", belowBeforeErr.Origin.Y, belowAfterErr.Origin.Y)
		}
	})
}
