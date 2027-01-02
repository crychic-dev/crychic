// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/assets"
	"crychic/internal/config"
	"crychic/internal/state"
)

func TestNarrowNotifyLevel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		shared   state.RoomNotifyLevel
		override config.RoomNotifyOverride
		want     state.RoomNotifyLevel
	}{
		{"follow keeps shared", state.RoomNotifyAll, config.RoomNotifyFollow, state.RoomNotifyAll},
		{"mentions narrows default", state.RoomNotifyDefault, config.RoomNotifyMentions, state.RoomNotifyMentions},
		{"mentions keeps mute", state.RoomNotifyMute, config.RoomNotifyMentions, state.RoomNotifyMute},
		{"off mutes all", state.RoomNotifyAll, config.RoomNotifyOff, state.RoomNotifyMute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := narrowNotifyLevel(tt.shared, tt.override); got != tt.want {
				t.Fatalf("narrowNotifyLevel = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTrayRoomState(t *testing.T) {
	t.Parallel()
	const room = id.RoomID("!room:example.org")
	tests := []struct {
		name  string
		room  state.Room
		level state.RoomNotifyLevel
		want  assets.TrayState
	}{
		{name: "read", room: state.Room{ID: room}, level: state.RoomNotifyDefault, want: assets.TrayStateRead},
		{name: "default quiet messages", room: state.Room{ID: room, UnreadMessages: 2}, level: state.RoomNotifyDefault, want: assets.TrayStateUnread},
		{name: "default notifications", room: state.Room{ID: room, UnreadNotifs: 1}, level: state.RoomNotifyDefault, want: assets.TrayStateImportant},
		{name: "unmuted notifications", room: state.Room{ID: room, UnreadNotifs: 1}, level: state.RoomNotifyAll, want: assets.TrayStateImportant},
		{name: "mention without highlight", room: state.Room{ID: room, UnreadMentions: 1}, level: state.RoomNotifyDefault, want: assets.TrayStateImportant},
		{name: "mention in muted room", room: state.Room{ID: room, UnreadMentions: 1}, level: state.RoomNotifyMute, want: assets.TrayStateImportant},
		{name: "highlight beats ordinary unread", room: state.Room{ID: room, UnreadMessages: 2, UnreadNotifs: 1, UnreadHighlights: 1}, level: state.RoomNotifyDefault, want: assets.TrayStateImportant},
		{name: "highlight in muted room", room: state.Room{ID: room, UnreadHighlights: 1}, level: state.RoomNotifyMute, want: assets.TrayStateImportant},
		{name: "muted messages", room: state.Room{ID: room, UnreadMessages: 2}, level: state.RoomNotifyMute, want: assets.TrayStateUnread},
		{name: "muted notifications", room: state.Room{ID: room, UnreadNotifs: 1}, level: state.RoomNotifyMute, want: assets.TrayStateUnread},
		{name: "mentions-only messages", room: state.Room{ID: room, UnreadMessages: 1}, level: state.RoomNotifyMentions, want: assets.TrayStateUnread},
		{name: "unmuted marked unread is ordinary", room: state.Room{ID: room, MarkedUnread: true}, level: state.RoomNotifyDefault, want: assets.TrayStateUnread},
		{name: "muted marked unread is ordinary", room: state.Room{ID: room, MarkedUnread: true}, level: state.RoomNotifyMute, want: assets.TrayStateUnread},
		{name: "space ignored", room: state.Room{ID: room, IsSpace: true, UnreadHighlights: 1}, level: state.RoomNotifyDefault, want: assets.TrayStateRead},
		{name: "mentions keeps highlight", room: state.Room{ID: room, UnreadHighlights: 1}, level: state.RoomNotifyMentions, want: assets.TrayStateImportant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := trayRoomState(&tt.room, tt.level); got != tt.want {
				t.Fatalf("trayRoomState = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTrayUnreadStateSingleStore(t *testing.T) {
	t.Parallel()
	const room = id.RoomID("!room:example.org")
	st := state.NewStore()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	check := func(name string, want assets.TrayState) {
		t.Helper()
		if got := a.trayUnreadState(); got != want {
			t.Fatalf("%s: trayUnreadState = %d, want %d", name, got, want)
		}
	}

	check("initial", assets.TrayStateRead)

	st.WithLock(func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room, UnreadMessages: 1}
	})
	check("quiet messages", assets.TrayStateUnread)

	st.WithLock(func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room, MarkedUnread: true}
	})
	check("marked unread", assets.TrayStateUnread)

	st.WithLock(func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room, NotifyLevel: state.RoomNotifyMute, UnreadMessages: 1}
	})
	check("muted messages", assets.TrayStateUnread)

	st.WithLock(func(s *state.Store) {
		s.Rooms[room].UnreadHighlights = 1
	})
	check("muted highlight", assets.TrayStateImportant)

	a.accountPrefs().SetRoomNotifyOverride(string(room), config.RoomNotifyOff)
	st.WithLock(func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room, UnreadMessages: 1}
	})
	check("device off messages", assets.TrayStateUnread)

	st.WithLock(func(s *state.Store) {
		s.Rooms[room].UnreadMentions = 1
	})
	check("device off mention", assets.TrayStateImportant)

	a.accountPrefs().SetRoomNotifyOverride(string(room), config.RoomNotifyMentions)
	st.WithLock(func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room, UnreadMessages: 1}
	})
	check("device mentions messages", assets.TrayStateUnread)

	st.WithLock(func(s *state.Store) {
		s.Rooms[room].UnreadHighlights = 1
	})
	check("device mentions highlight", assets.TrayStateImportant)

	a.accountPrefs().SetRoomNotifyOverride(string(room), config.RoomNotifyFollow)
	st.WithLock(func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room}
		s.Rooms["!space:example.org"] = &state.Room{ID: "!space:example.org", IsSpace: true, UnreadHighlights: 1}
	})
	check("space ignored", assets.TrayStateRead)

	const replacement = id.RoomID("!new:example.org")
	st.WithLock(func(s *state.Store) {
		s.Rooms[room] = &state.Room{ID: room, ReplacedBy: replacement, UnreadHighlights: 1}
	})
	check("upgrade not followed", assets.TrayStateImportant)
	st.WithLock(func(s *state.Store) {
		s.Rooms[replacement] = &state.Room{ID: replacement}
	})
	check("upgrade followed", assets.TrayStateRead)

	st.WithLock(func(s *state.Store) {
		s.Invites["!invite:example.org"] = state.Invite{RoomID: "!invite:example.org"}
	})
	check("invite is important", assets.TrayStateImportant)

	st.WithLock(func(s *state.Store) {
		delete(s.Invites, "!invite:example.org")
	})
	check("invite cleared", assets.TrayStateRead)
}

func TestTrayUnreadStateAggregatesAccounts(t *testing.T) {
	t.Parallel()
	a, _, alice, bob, _ := newMultiAccountTestApp(t)
	check := func(name string, want assets.TrayState) {
		t.Helper()
		if got := a.trayUnreadState(); got != want {
			t.Fatalf("%s: trayUnreadState = %d, want %d", name, got, want)
		}
	}

	check("initial", assets.TrayStateRead)

	bob.Store.WithLock(func(s *state.Store) {
		s.Rooms["!beta:example.org"].NotifyLevel = state.RoomNotifyMute
		s.Rooms["!beta:example.org"].UnreadMessages = 2
	})
	check("background muted unread", assets.TrayStateUnread)

	alice.Store.WithLock(func(s *state.Store) {
		s.Rooms["!alpha:example.org"].UnreadHighlights = 1
	})
	check("active highlight beats muted unread", assets.TrayStateImportant)

	alice.Store.WithLock(func(s *state.Store) {
		s.Rooms["!alpha:example.org"].UnreadHighlights = 0
		s.Rooms["!alpha:example.org"].NotifyLevel = state.RoomNotifyDefault
		s.Rooms["!alpha:example.org"].UnreadMessages = 1
	})
	check("active quiet unread", assets.TrayStateUnread)

	alice.Store.WithLock(func(s *state.Store) {
		s.Rooms["!alpha:example.org"].UnreadMessages = 0
	})
	check("background muted unread again", assets.TrayStateUnread)

	bob.Store.WithLock(func(s *state.Store) {
		s.Rooms["!beta:example.org"].NotifyLevel = state.RoomNotifyDefault
		s.Rooms["!beta:example.org"].UnreadNotifs = 1
	})
	check("background unmuted unread", assets.TrayStateImportant)

	bob.Store.WithLock(func(s *state.Store) {
		s.Rooms["!beta:example.org"].UnreadMessages = 0
		s.Rooms["!beta:example.org"].UnreadNotifs = 0
		s.Invites["!invite:example.org"] = state.Invite{RoomID: "!invite:example.org"}
	})
	check("background account invite", assets.TrayStateImportant)

	bob.Store.WithLock(func(s *state.Store) {
		delete(s.Invites, "!invite:example.org")
	})
	check("all read again", assets.TrayStateRead)
}

func TestTrayStatusTracksAccountChanges(t *testing.T) {
	t.Parallel()
	a, _, _, bob, drv := newMultiAccountTestApp(t)
	cx := a.chatRootScope()
	a.trayStatus = core.NewSignal(cx, a.trayUnreadState())
	a.watchTrayStatus(cx)
	if got := a.trayStatus.GetUntracked(); got != assets.TrayStateRead {
		t.Fatalf("initial tray status = %d, want %d", got, assets.TrayStateRead)
	}

	bob.Store.WithLock(func(s *state.Store) {
		s.Rooms["!beta:example.org"].NotifyLevel = state.RoomNotifyMute
		s.Rooms["!beta:example.org"].UnreadMessages = 1
	})
	a.onAccountChanged(bob.ID)
	waitUntil(t, drv, "background muted unread tray status", func() bool {
		return a.trayStatus.GetUntracked() == assets.TrayStateUnread
	})

	bob.Store.WithLock(func(s *state.Store) {
		s.Rooms["!beta:example.org"].UnreadMentions = 1
	})
	a.onAccountChanged(bob.ID)
	waitUntil(t, drv, "background mention tray status", func() bool {
		return a.trayStatus.GetUntracked() == assets.TrayStateImportant
	})
}

func TestTrayUnreadStateSkipsLockedAccounts(t *testing.T) {
	t.Parallel()
	mgr, _, _ := startLockedAccount(t)
	bound := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), state.NewStore())
	bound.BindAccountManager(mgr)
	if got := bound.trayUnreadState(); got != assets.TrayStateRead {
		t.Fatalf("locked account trayUnreadState = %d, want %d", got, assets.TrayStateRead)
	}
}
