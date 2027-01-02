// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/state"
)

func TestTimelineFadesInWhenRoomLands(t *testing.T) {
	t.Parallel()
	const first, second = id.RoomID("!first:example.org"), id.RoomID("!second:example.org")
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn, s.Account.Verified, s.Account.UserID = true, true, "@me:example.org"
		for _, rid := range []id.RoomID{first, second} {
			s.Rooms[rid] = &state.Room{ID: rid, Name: string(rid)}
			s.UpsertMessageLocked(rid, &state.Message{
				EventID: id.EventID("$" + string(rid)), RoomID: rid, Sender: "@alice:example.org", SenderName: "Alice",
				Timestamp: time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC), MsgType: "m.text", Body: "hello",
			})
		}
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(first)
	loadingServiceFor(a)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1100, 720))

	requireVisible := func(rid id.RoomID) {
		t.Helper()
		waitUntil(t, app, "room landed", func() bool { return a.selectedRoom.Get() == rid && a.chatView.IsRestored() })
		app.Advance(2 * roomEnterDuration)
		for v := app.Find("id:chat-timeline-scroll"); v != nil; v = v.Parent {
			if opacity := v.Animated.Apply(v.Style).Opacity; opacity != 1 {
				t.Fatalf("timeline of %s stays at opacity %v", rid, opacity)
			}
		}
	}
	requireVisible(first)
	a.postToRoot(func(*core.Scope) { a.openRoom(second) })
	requireVisible(second)
}
