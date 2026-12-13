// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"testing"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func installFocus(s *state.Store, target id.EventID, ids ...id.EventID) {
	s.WithLock(func(s *state.Store) {
		s.SetFocusedTimelineLocked(room, &state.FocusedTimeline{TargetEventID: target, Messages: events(ids...)})
	})
}

func TestJumpAndReturn(t *testing.T) {
	s := fixture("$one", "$two", "$three")
	s.WithLock(func(s *state.Store) { s.Timelines[room][2].IsPending = true })
	r := open(t, s)
	for _, bad := range []id.EventID{"", "~txn", "status-group:$one", "$", "$three"} {
		if r.Jump(bad) {
			t.Fatalf("jumped to %s", bad)
		}
	}
	expect(t, r, Placement{End: true})
	if !r.Jump("$one") || !r.Pending().Explicit() || r.BeginLookup() != nil {
		t.Fatal("local event requested transport or lost highlight")
	}
	expect(t, r, Placement{Event: "$one"})
	r.Reflow()
	if r.Pending().Explicit() {
		t.Fatal("highlight repeated on reflow")
	}
	expect(t, r, Placement{Event: "$one"})
	if !r.Jump("$edit") {
		t.Fatal("missing event rejected")
	}
	ticket := r.BeginLookup()
	if ticket == nil || ticket.Stream() != r.Snapshot().Stream || ticket.Event() != "$edit" || ticket.Marker() || r.BeginLookup() != nil {
		t.Fatal("invalid lookup")
	}
	if !ticket.Accept(func() (id.EventID, bool) {
		installFocus(s, "$original", "$before", "$original", "$after")
		return "$original", false
	}) || !r.Pending().Explicit() || ticket.Context().Err() == nil || ticket.Fail() {
		t.Fatal("resolved context not consumed once")
	}
	expect(t, r, Placement{Event: "$original"})
	if r.ReturnToLive(nil) || r.ReturnToLive(func(state.TimelineStream) bool { return false }) || r.Pending() != nil {
		t.Fatal("dismissal moved without acceptance")
	}
	if !r.ReturnToLive(func(stream state.TimelineStream) bool {
		if stream.Focus != "$original" {
			t.Fatal("wrong stream")
		}
		s.WithLock(func(s *state.Store) { s.ClearFocusedTimelineLocked(room) })
		return true
	}) || r.Snapshot().Stream.Focus != "" {
		t.Fatal("return rejected")
	}
	expect(t, r, Placement{End: true})
	if !r.ReturnToLive(nil) {
		t.Fatal("live end used transport")
	}
	expect(t, r, Placement{End: true})
}

func TestLookupSupersession(t *testing.T) {
	for _, change := range []string{"input", "record", "new", "close", "page", "focus", "rejoin", "end"} {
		t.Run(change, func(t *testing.T) {
			s := fixture("$live")
			r := open(t, s)
			r.Jump("$past")
			ticket := r.BeginLookup()
			switch change {
			case "input":
				r.Interrupt()
			case "record":
				r.Record(r.Snapshot(), "$live", 9, false)
			case "new":
				r.Jump("$next")
			case "close":
				r.Close()
			case "page":
				replace(s, "$past", "$live")
			case "focus":
				installFocus(s, "$other", "$past", "$other")
			case "rejoin":
				s.WithLock(func(s *state.Store) {
					s.DropTimelinesLocked(room)
					s.Timelines[room] = events("$live")
					s.TimelineRev[room]++
				})
				_ = open(t, s)
			case "end":
				r.ReturnToLive(nil)
			}
			if ticket.Accept(func() (id.EventID, bool) {
				t.Fatal("stale worker installed a context")
				return "", false
			}) || ticket.Fail() || ticket.Context().Err() == nil {
				t.Fatal("ticket still active")
			}
			switch change {
			case "new":
				next := r.BeginLookup()
				if next == nil || next.Event() != "$next" || !next.Fail() || r.Pending() != nil || r.CanRetryRestore() {
					t.Fatal("failed jump moved the reader")
				}
			case "page":
				expect(t, r, Placement{Event: "$past"})
			case "end":
				expect(t, r, Placement{End: true})
			default:
				if r.Pending() != nil {
					t.Fatal("stale movement")
				}
			}
		})
	}
}

func TestLookupHydrationAndRetry(t *testing.T) {
	s := fixture()
	s.WithLock(func(s *state.Store) {
		s.ReadPositions[room] = state.ReadPosition{ScrollAnchorID: "$anchor", ScrollAnchorOffset: -19}
	})
	r := open(t, s)
	ticket := r.BeginLookup()
	if !ticket.Fail() || ticket.Fail() || !r.CanRetryRestore() || r.BeginLookup() != nil {
		t.Fatal("missing empty-window retry")
	}
	if _, ok := r.Pending().Resolve(); ok {
		t.Fatal("placement without events")
	}
	replace(s, "$first", "$last")
	r.Refresh()
	expect(t, r, Placement{Event: "$first"})
	if !r.RetryRestore() || r.CanRetryRestore() {
		t.Fatal("retry not consumed")
	}
	next := r.BeginLookup()
	if next == nil || next == ticket || !next.Accept(func() (id.EventID, bool) {
		installFocus(s, "$anchor", "$anchor", "$after")
		return "$anchor", false
	}) || r.Pending().Explicit() {
		t.Fatal("retry failed")
	}
	expect(t, r, Placement{Event: "$anchor", Offset: -19})
	empty := fixture()
	other := open(t, empty)
	other.Jump("$wanted")
	replace(empty, "$wanted", "$new")
	other.Refresh()
	expect(t, other, Placement{Event: "$wanted"})
}

func TestLookupHiddenMarker(t *testing.T) {
	for _, test := range []struct {
		name     string
		messages []id.EventID
		resolved id.EventID
		first    bool
		divider  int
		want     Placement
	}{
		{"exact", []id.EventID{"$marker", "$after"}, "$marker", false, 1, Placement{Unread: true, Event: "$after"}},
		{"next", []id.EventID{"$old", "$after", "$later"}, "$after", true, 1, Placement{Unread: true, Event: "$after"}},
		{"previous", []id.EventID{"$old", "$before"}, "$before", false, -1, Placement{Event: "$before"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := fixture("$live")
			s.WithLock(func(s *state.Store) {
				s.ReadPositions[room] = state.ReadPosition{EventID: "$marker"}
				s.Rooms[room].UnreadMainMessages = 15
			})
			r := open(t, s)
			ticket := r.BeginLookup()
			if ticket == nil || !ticket.Marker() || !ticket.Accept(func() (id.EventID, bool) {
				installFocus(s, test.resolved, test.messages...)
				return test.resolved, test.first
			}) || r.UnreadAt() != test.divider || r.Pending().Explicit() {
				t.Fatalf("marker resolution: divider %d", r.UnreadAt())
			}
			expect(t, r, test.want)
		})
	}
}

func TestThreadJumpIsLocal(t *testing.T) {
	s := fixture("$root", "$main")
	s.WithLock(func(s *state.Store) {
		thread := s.OpenThreadLocked(room, "$root")
		thread.Messages = events("$root", "$reply")
		thread.Messages[1].ThreadRoot = "$root"
	})
	r := Open(t.Context(), s, state.TimelineTarget{Room: room, Thread: "$root"})
	defer r.Close()
	if !r.Jump("$reply") || r.Jump("$main") || r.BeginLookup() != nil {
		t.Fatal("cross-stream lookup")
	}
	expect(t, r, Placement{Event: "$reply"})
	if !r.ReturnToLive(nil) {
		t.Fatal("thread end rejected")
	}
	expect(t, r, Placement{End: true})
}
