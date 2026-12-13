// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"context"
	"errors"
	"testing"

	"pingwink/internal/state"
)

func TestPagesFollowStreamAndDirection(t *testing.T) {
	s := fixture("$a")
	r := open(t, s)
	if r.BeginPage(Newer, false) != nil {
		t.Fatal("newer in live")
	}
	live := r.BeginPage(Older, false)
	if live == nil || r.BeginPage(Older, false) != nil || live.Stream().Room != room {
		t.Fatal("missing or duplicate page")
	}
	s.WithLock(func(s *state.Store) {
		s.SetFocusedTimelineLocked(room, &state.FocusedTimeline{TargetEventID: "$past", Messages: events("$past"), StartToken: "older", EndToken: "newer"})
	})
	r.Refresh()
	if live.Context().Err() == nil || live.Finish(nil) {
		t.Fatal("old stream survived")
	}
	older, newer := r.BeginPage(Older, false), r.BeginPage(Newer, false)
	if older == nil || newer == nil || older.Direction() != Older || newer.Direction() != Newer || older.Stream().Focus != "$past" {
		t.Fatal("independent directions")
	}
	if !older.Finish(errors.New("offline")) || !r.PageFailed(Older) || r.PageFailed(Newer) || r.BeginPage(Older, false) != nil {
		t.Fatal("failure loop")
	}
	retry := r.BeginPage(Older, true)
	if retry == nil || retry == older || older.Finish(nil) || r.BeginPage(Older, true) != nil || r.PageFailed(Older) {
		t.Fatal("stale completion")
	}
	if !retry.Finish(context.Canceled) || r.PageFailed(Older) {
		t.Fatal("visible cancellation")
	}
	s.WithLock(func(s *state.Store) {
		window := s.FocusedTimelines[room]
		window.HistoryStart = state.HistoryReached
		window.EndToken = ""
		window.Rev++
	})
	if !newer.Finish(nil) {
		t.Fatal("new revision invalidated request")
	}
	r.Refresh()
	if r.BeginPage(Older, false) != nil || r.BeginPage(Newer, false) != nil {
		t.Fatal("requested exhausted history")
	}
}

func TestPageCancellationAndLostMembership(t *testing.T) {
	s := fixture("$a")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := Open(ctx, s, state.TimelineTarget{Room: room})
	defer r.Close()
	s.WithLock(func(s *state.Store) { s.Rooms[room].LoadingOlder = true })
	if r.BeginPage(Older, false) != nil {
		t.Fatal("ignored loading")
	}
	s.WithLock(func(s *state.Store) { s.Rooms[room].LoadingOlder = false })
	page := r.BeginPage(Older, false)
	if page == nil {
		t.Fatal("no page")
	}
	cancel()
	if page.Context().Err() == nil || page.Finish(nil) || r.Snapshot() != nil || r.Pending() != nil || r.Refresh() {
		t.Fatal("retained sign-in")
	}
	next := open(t, s)
	p := next.BeginPage(Older, false)
	s.WithLock(func(s *state.Store) { delete(s.Rooms, room); s.DropTimelinesLocked(room) })
	if p.Finish(errors.New("late")) || next.PageFailed(Older) || next.Refresh() {
		t.Fatal("lost membership accepted result")
	}
}

func TestThreadPageReopen(t *testing.T) {
	s := fixture("$root")
	start := func(s *state.Store) { s.OpenThreadLocked(room, "$root").NextBatch = "more" }
	s.WithLock(start)
	r := Open(t.Context(), s, state.TimelineTarget{Room: room, Thread: "$root"})
	defer r.Close()
	first := r.BeginPage(Older, false)
	if first == nil || r.BeginPage(Newer, false) != nil {
		t.Fatal("thread direction")
	}
	s.WithLock(start)
	if first.Finish(nil) {
		t.Fatal("stale session before refresh")
	}
	if r.Refresh() || r.Snapshot() != nil || first.Context().Err() == nil || r.BeginPage(Older, false) != nil {
		t.Fatal("old task adopted a reopened session")
	}
	reopened := Open(t.Context(), s, state.TimelineTarget{Room: room, Thread: "$root"})
	if reopened == nil || reopened == r {
		t.Fatal("missing fresh reader")
	}
	second := reopened.BeginPage(Older, false)
	if second == nil || second.Stream() == first.Stream() {
		t.Fatal("did not rebind")
	}
	reopened.Close()
	if second.Context().Err() == nil || second.Finish(nil) {
		t.Fatal("closed task")
	}
}
