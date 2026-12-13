// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

const room id.RoomID = "!garden:test"

func events(ids ...id.EventID) []*state.Message {
	var out []*state.Message
	for i, event := range ids {
		out = append(out, &state.Message{RoomID: room, EventID: event, Sender: "@a:test", Timestamp: time.Unix(int64(i+1), 0)})
	}
	return out
}

func fixture(ids ...id.EventID) *state.Store {
	s := state.NewStore()
	s.WithLock(func(s *state.Store) {
		s.Account = state.AccountState{LoggedIn: true, UserID: "@me:test"}
		s.Rooms[room] = &state.Room{ID: room, HistoryStart: state.HistoryMore}
		s.Timelines[room] = events(ids...)
		s.TimelineRev[room]++
	})
	return s
}

func replace(s *state.Store, ids ...id.EventID) {
	s.WithLock(func(s *state.Store) { s.Timelines[room] = events(ids...); s.TimelineRev[room]++ })
}

func open(t *testing.T, s *state.Store) *Reader {
	t.Helper()
	r := Open(t.Context(), s, state.TimelineTarget{Room: room})
	if r == nil {
		t.Fatal("open reader")
	}
	t.Cleanup(r.Close)
	return r
}

func expect(t *testing.T, r *Reader, want Placement) {
	t.Helper()
	move := r.Pending()
	if move == nil {
		t.Fatal("no pending placement", want)
	}
	if got, ok := move.Resolve(); !ok || got != want {
		t.Fatalf("got %+v, %v want %+v", got, ok, want)
	}
	if _, ok := move.Resolve(); ok || r.Pending() != nil {
		t.Fatal("movement repeated")
	}
}

func TestEditingKeepsOnlyHeldAnchor(t *testing.T) {
	s := fixture("$a", "$b")
	r := open(t, s)
	expect(t, r, Placement{End: true})
	r.Editing()
	replace(s, "$a", "$b", "$c")
	if !r.Refresh() || r.Pending() != nil {
		t.Fatal("typing still followed delivery")
	}
	if !r.Record(r.Snapshot(), "$a", -9, false) {
		t.Fatal("missing held position")
	}
	r.Reflow()
	stale := r.Pending()
	page := r.BeginPage(Older, false)
	r.Editing()
	if stale == nil || r.Pending() != nil || page == nil || page.Context().Err() != nil {
		t.Fatal("editing did not retire just the movement")
	}
	if _, ok := stale.Resolve(); ok {
		t.Fatal("interrupted placement reclaimed the list")
	}
	r.Reflow()
	expect(t, r, Placement{Event: "$a", Offset: -9})
}

func TestAnchorSurvivesPrependAndLoss(t *testing.T) {
	s := fixture("$a", "$b", "$c", "$d")
	s.WithLock(func(s *state.Store) {
		s.ReadPositions[room] = state.ReadPosition{ScrollAnchorID: "$b", ScrollAnchorOffset: 13, EventID: "$c"}
	})
	r := open(t, s)
	expect(t, r, Placement{Event: "$b", Offset: 13})
	old := r.Snapshot()
	r.Reflow()
	replace(s, "$earlier", "$a", "$b", "$c", "$d")
	r.Refresh()
	if r.Record(old, "$c", 20, true) {
		t.Fatal("stale scroll took over")
	}
	expect(t, r, Placement{Event: "$b", Offset: 13})
	replace(s, "$earlier", "$a", "$c", "$d")
	r.Refresh()
	expect(t, r, Placement{Event: "$c"})
	replace(s, "$earlier", "$a")
	r.Refresh()
	expect(t, r, Placement{Event: "$a"})
	if r.Snapshot().Position != old.Position {
		t.Fatal("restoration wrote a read marker")
	}
}

func TestFollowYieldsToInput(t *testing.T) {
	s := fixture("$a", "$b")
	r := open(t, s)
	expect(t, r, Placement{End: true})
	replace(s, "$a", "$b", "$c")
	r.Refresh()
	follow := r.Pending()
	if follow == nil {
		t.Fatal("not following")
	}
	r.Interrupt()
	if _, ok := follow.Resolve(); ok {
		t.Fatal("interrupted follow")
	}
	r.Reflow()
	if r.Pending() != nil {
		t.Fatal("reflow revived interrupted movement")
	}
	if !r.Record(r.Snapshot(), "$b", -3, false) {
		t.Fatal("user position lost")
	}
	replace(s, "$a", "$b", "$c", "$d")
	r.Refresh()
	if r.Pending() != nil {
		t.Fatal("held reader followed")
	}
	r.Reflow()
	expect(t, r, Placement{Event: "$b", Offset: -3})
	r.Record(r.Snapshot(), "$c", 4, true)
	replace(s, "$a", "$b", "$c", "$d", "$e")
	r.Refresh()
	expect(t, r, Placement{End: true})
}

func TestTransactionEchoKeepsOffset(t *testing.T) {
	s := fixture("$a", "~pending", "$b")
	s.WithLock(func(s *state.Store) {
		m := s.Timelines[room][1]
		m.Sender = "@me:test"
		m.IsPending = true
		m.TransactionID = "txn"
	})
	r := open(t, s)
	r.Record(r.Snapshot(), "~pending", 7, false)
	s.WithLock(func(s *state.Store) {
		s.Timelines[room] = events("$a", "$other", "$mine", "$b")
		s.Timelines[room][1].TransactionID = "txn"
		s.Timelines[room][2].TransactionID = "txn"
		s.Timelines[room][2].Sender = "@me:test"
		s.TimelineRev[room]++
	})
	r.Refresh()
	expect(t, r, Placement{Event: "$mine", Offset: 7})
}

func TestUnreadHydrationAndVisit(t *testing.T) {
	s := fixture("$c")
	s.WithLock(func(s *state.Store) {
		s.Timelines[room][0].Timestamp = time.Unix(3, 0)
		s.ReadPositions[room] = state.ReadPosition{EventID: "$a", Timestamp: time.Unix(1, 0)}
	})
	r := open(t, s)
	move := r.Pending()
	if _, ok := move.Resolve(); ok || move.Missing() != "$a" || r.UnreadAt() != -1 {
		t.Fatal("premature restoration")
	}
	replace(s, "$a", "$b", "$c")
	r.Refresh()
	expect(t, r, Placement{Event: "$b", Unread: true})
	s.WithLock(func(s *state.Store) {
		s.ReadPositions[room] = state.ReadPosition{EventID: "$c", Timestamp: time.Unix(3, 0)}
	})
	r.Refresh()
	if r.UnreadAt() != 1 || r.Pending() != nil {
		t.Fatal("marker followed reading")
	}
	next := open(t, s)
	if next.UnreadAt() != -1 {
		t.Fatal("reentry retained marker")
	}
	expect(t, next, Placement{End: true})
}

func TestRestoreContextAndInterruption(t *testing.T) {
	for _, interrupt := range []bool{false, true} {
		s := fixture("$live")
		s.WithLock(func(s *state.Store) {
			s.Rooms[room].UnreadMainMessages = 300
			s.ReadPositions[room] = state.ReadPosition{EventID: "$past"}
		})
		r := open(t, s)
		m := r.Pending()
		if m.Missing() != "$past" {
			t.Fatal("missing marker")
		}
		if fallback, ok := m.Fallback(); !ok || fallback.Event != "$live" || fallback.End {
			t.Fatal("fallback jumped to end")
		}
		if !r.RetryRestore() || r.Pending() == m || r.Pending().Missing() != "$past" {
			t.Fatal("retry lost target")
		}
		if interrupt {
			r.Interrupt()
		}
		s.WithLock(func(s *state.Store) {
			s.SetFocusedTimelineLocked(room, &state.FocusedTimeline{TargetEventID: "$past", Messages: events("$past", "$next")})
		})
		r.Refresh()
		if interrupt {
			if r.Pending() != nil {
				t.Fatal("late focus reclaimed scroll")
			}
		} else {
			expect(t, r, Placement{Event: "$next", Unread: true})
		}
	}
}

func TestThreadOwnsReading(t *testing.T) {
	s := fixture("$root")
	s.WithLock(func(s *state.Store) {
		s.ReadPositions[room] = state.ReadPosition{ScrollAnchorID: "$unrelated"}
		tt := s.OpenThreadLocked(room, "$root")
		tt.Messages = events("$root", "$one", "$two")
		for _, m := range tt.Messages[1:] {
			m.ThreadRoot = "$root"
		}
		s.ThreadUnread[room] = map[id.EventID]state.UnreadCounts{"$root": {Messages: 1}}
	})
	r := Open(t.Context(), s, state.TimelineTarget{Room: room, Thread: "$root"})
	defer r.Close()
	expect(t, r, Placement{Event: "$two", Unread: true})
	if r.UnreadAt() != 2 {
		t.Fatal("thread boundary")
	}
	s.WithLock(func(s *state.Store) { s.OpenThreadLocked(room, "$other") })
	if r.Refresh() || r.Snapshot() != nil {
		t.Fatal("reader crossed threads")
	}
}
