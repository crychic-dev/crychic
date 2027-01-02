// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/matrix/media"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/ui/mediaview"
)

func TestSidebarAvatarAcrossRoomSwitch(t *testing.T) {
	t.Parallel()
	const room = id.RoomID("!lobby:example.org")
	const sidebar = "id:room-sidebar-list >> "
	const avatar = sidebar + "role:image"
	first := avatarMediaRef("mxc://example.org/alice")
	second := avatarMediaRef("mxc://example.org/bob")
	alice, bob := encodeUITestPNG(t, 16, 16), encodeUITestPNG(t, 24, 24)
	reload, release := context.WithCancel(t.Context())
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) > 2 {
			<-reload.Done()
		}
		switch r.URL.Path {
		case "/_matrix/client/v1/media/thumbnail/example.org/alice":
			_, _ = w.Write(alice)
		case "/_matrix/client/v1/media/thumbnail/example.org/bob":
			_, _ = w.Write(bob)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	defer release()
	mgr := media.New(testMediaSession(srv.URL), nil)
	mgr.SetMemoryLimits(1, 1<<20)
	fetch := func(ref mxmedia.Ref) {
		t.Helper()
		if _, err := mgr.Fetch(t.Context(), ref); err != nil {
			t.Fatal(err)
		}
	}
	fetch(first)
	a, st, app := newMobileBackTestApp(t, mobileTestEnv(), func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room, Name: "Lobby", Abbr: "L", HistoryStart: state.HistoryReached}
	})
	serviceFor(a).MediaFn = func() backend.Media { return mgr }
	update := func(mxc id.ContentURIString) {
		st.WithLock(func(s *state.Store) { s.Rooms[room].AvatarMXC = mxc })
		a.NotifyStateChanged()
		app.Advance(0)
	}
	check := func(v *nsgotest.View, size int) {
		t.Helper()
		if opacity := v.Animated.Apply(v.Style).Opacity; opacity != 1 {
			t.Errorf("cached avatar opacity = %v, want 1", opacity)
		}
		if p := v.Image.Source.Pixels; p == nil || p.Rect.Dx() != size {
			t.Errorf("want %dpx avatar without a platform decode, got %d encoded bytes", size, len(v.Image.Source.Data))
		}
	}
	update(first.MXC)
	check(app.Find(avatar), 16)
	app.Settle()
	app.Press(sidebar + "text:Lobby")
	app.Advance(0)
	check(app.FindMounted("id:chat-header >> role:image"), 16)
	app.Settle()
	if a.activePane.Get() != paneChat {
		t.Fatal("room did not open")
	}
	app.Back()
	app.Advance(0)
	check(app.FindMounted(avatar), 16)
	app.Settle()
	before := app.Find(avatar).ID

	// Evict the mounted avatar from L1, then change only the unread badge.
	fetch(second)
	st.WithLock(func(s *state.Store) { s.Rooms[room].UnreadMessages++ })
	a.NotifyStateChanged()
	app.Advance(0)
	check(app.Find(avatar), 16)
	if app.Find(avatar).ID != before {
		t.Fatal("unread change remounted the avatar")
	}
	update("")
	if !app.Exists(sidebar+"text:/^L$/") || app.Exists(avatar) {
		t.Fatal("cleared avatar did not show initials")
	}
	update(second.MXC)
	check(app.Find(avatar), 24)
	if n := requests.Load(); n != 2 {
		t.Fatalf("requests = %d, want one per avatar", n)
	}

	// A real cache miss still fades in when the download finishes.
	update(first.MXC)
	if app.Exists(avatar) {
		t.Fatal("previous avatar visible during replacement")
	}
	release()
	waitUntil(t, app, "avatar download", func() bool { return app.Exists(avatar) })
	app.Advance(mediaview.FadeDuration / 2)
	if opacity := app.Animated(avatar).Opacity; opacity <= 0 || opacity >= 1 {
		t.Fatalf("halfway through the first load, opacity = %v", opacity)
	}
	app.Advance(mediaview.FadeDuration)
	check(app.Find(avatar), 16)
}
