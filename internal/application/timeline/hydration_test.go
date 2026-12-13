// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"testing"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestUnreadWhileThreadOpens(t *testing.T) {
	s := fixture("$root")
	s.WithLock(func(s *state.Store) {
		tt := s.OpenThreadLocked(room, "$root")
		tt.LoadingOlder = true
		s.ThreadUnread[room] = map[id.EventID]state.UnreadCounts{"$root": {Messages: 2}}
	})
	r := Open(t.Context(), s, state.TimelineTarget{Room: room, Thread: "$root"})
	defer r.Close()
	if p, ok := r.Pending().Resolve(); ok || p.Event != "" || r.UnreadAt() != -1 {
		t.Fatal("root mistaken for replies")
	}
	s.WithLock(func(s *state.Store) {
		tt := s.ThreadTimelines[room]
		tt.Messages = events("$root", "$a", "$b", "$c", "~d")
		for _, m := range tt.Messages[1:] {
			m.ThreadRoot = "$root"
		}
		tt.Messages[4].IsPending = true
		tt.Rev++
		s.SetThreadUnreadLocked(room, nil)
	})
	r.Refresh()
	if _, ok := r.Pending().Resolve(); ok {
		t.Fatal("unfinished page")
	}
	s.WithLock(func(s *state.Store) { s.ThreadTimelines[room].LoadingOlder = false })
	r.Refresh()
	expect(t, r, Placement{Unread: true, Event: "$b"})
}

func TestCountOnlyWindow(t *testing.T) {
	s := fixture("$c", "$d")
	s.WithLock(func(s *state.Store) { s.Rooms[room].UnreadMainMessages = 3 })
	r := open(t, s)
	if r.UnreadAt() != -1 {
		t.Fatal("invented boundary")
	}
	expect(t, r, Placement{Event: "$c"})
	replace(s, "$c", "$d", "$e")
	r.Refresh()
	if r.UnreadAt() != -1 || r.Pending() != nil {
		t.Fatal("count shifted with new message")
	}
	replace(s, "$a", "$b", "$c", "$d", "$e")
	r.Refresh()
	if r.UnreadAt() != 1 || r.Pending() != nil {
		t.Fatal("did not place frozen count after prepend")
	}
	s.WithLock(func(s *state.Store) { s.Rooms[room].UnreadMainMessages = 5 })
	next := open(t, s)
	expect(t, next, Placement{Unread: true, Event: "$a"})
}

func TestTransientFocusInvalidatesLivePage(t *testing.T) {
	s := fixture("$live")
	r := open(t, s)
	snap := r.Snapshot()
	p := r.BeginPage(Older, false)
	s.WithLock(func(s *state.Store) {
		s.SetFocusedTimelineLocked(room, &state.FocusedTimeline{TargetEventID: "$other"})
		s.ClearFocusedTimelineLocked(room)
	})
	if p.Finish(nil) || r.Record(snap, "$live", 0, true) {
		t.Fatal("old live stream revived")
	}
	r.Refresh()
	if _, ok := r.Item(snap, 0); ok {
		t.Fatal("stale cell accepted")
	}
	if item, ok := r.Item(r.Snapshot(), 0); !ok || item.Message.EventID != "$live" {
		t.Fatal("current cell lost")
	}
	if r.Pending() != nil {
		t.Fatal("unsolicited return to end")
	}
}

func TestPersistedGroupAnchor(t *testing.T) {
	s := fixture("$status", "$next")
	s.WithLock(func(s *state.Store) {
		s.ReadPositions[room] = state.ReadPosition{ScrollAnchorID: "status-group:$status", ScrollAnchorOffset: 8}
	})
	r := open(t, s)
	expect(t, r, Placement{Event: "$status", Offset: 8})
}
