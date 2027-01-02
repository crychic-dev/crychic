// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestChatRestoreAfterHistoryLoad(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		focused bool
		anchor  bool
	}{
		{"live marker", false, false},
		{"focused marker", true, false},
		{"live anchor", false, true},
		{"focused anchor", true, true},
	} {
		for _, order := range []string{"callback first", "notification first"} {
			t.Run(tc.name+"/"+order, func(t *testing.T) {
				testChatRestoreHistory(t, tc.focused, tc.anchor, order)
			})
		}
	}
}

func testChatRestoreHistory(t *testing.T, focused, anchor bool, order string) {
	a, st, rid, t0 := newMarkerOutsideWindowApp(t)
	v := a.chatView
	const target = id.EventID("$f9")
	if !anchor {
		// Another pane's window never lands this one.
		a.paneID = "split"
		st.WithLock(func(s *state.Store) {
			s.SetFocusedTimelineLocked(rid, mxmodel.MainPaneID, &state.FocusedTimeline{
				TargetEventID: "$other5", Messages: unreadTestMessages(rid, "other", t0, 0, 30),
			})
		})
	}
	if anchor {
		st.WithLock(func(s *state.Store) {
			pos := s.ReadPositions[rid]
			pos.ScrollAnchorID, pos.ScrollAnchorOffset = target, 14
			s.ReadPositions[rid] = pos
		})
	}
	release := make(chan struct{})
	open := openMarkerFn(st, func(context.Context, id.RoomID, id.EventID) (id.EventID, bool) { return target, true })
	loadingServiceFor(a).OpenTimelineFn = func(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
		select {
		case <-release:
		case <-ctx.Done():
			return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Err: ctx.Err()}
		}
		return open(ctx, req)
	}
	app := startPendingRestore(t, a, rid)
	st.WithLock(func(s *state.Store) {
		partial := unreadTestMessages(rid, "p", t0.Add(time.Hour), 0, 20)
		s.Timelines[rid] = append(partial, s.Timelines[rid]...)
		s.TimelineRev[rid]++
	})
	v.SyncFromStore(nil)
	if !v.IsLoadingRoom() || !v.IsEmpty() {
		t.Fatal("a loading room must not mount a partial backfill")
	}
	var session uint64
	st.WithLock(func(s *state.Store) {
		older := unreadTestMessages(rid, "f", t0, 0, 40)
		if focused {
			session = s.SetFocusedTimelineLocked(rid, a.paneID, &state.FocusedTimeline{
				TargetEventID: target, Messages: older, HistoryEnd: state.HistoryMore,
			})
		} else {
			s.Timelines[rid] = append(older, s.Timelines[rid]...)
			s.TimelineRev[rid]++
		}
	})
	var first *chatPinTarget
	checkLanding := func() {
		t.Helper()
		model := v.modelSig.GetUntracked()
		if !v.IsRestored() || model.IndexByEventID(target) < 0 || model.Source.FocusedSession != session || v.IsFocused() != focused {
			t.Fatalf("live=%v target row=%d session=%d (want %d) focused=%v", v.IsRestored(), model.IndexByEventID(target), model.Source.FocusedSession, session, v.IsFocused())
		}
		want := chatPinTarget{rowIndex: model.UnreadDividerRow, viewPos: 1}
		if anchor {
			want = chatPinTarget{rowIndex: model.IndexByEventID(target), viewOffset: -14}
		}
		if v.lastPin == nil || *v.lastPin != want || a.highlightedEvent.GetUntracked() != "" {
			t.Fatalf("pin=%+v want %+v, highlight=%q", v.lastPin, want, a.highlightedEvent.GetUntracked())
		}
		if first != nil && v.lastPin != first {
			t.Fatal("history load positioned the timeline twice")
		}
		first = v.lastPin
	}
	if order == "notification first" {
		v.SyncFromStore(nil)
		if !v.IsLoadingRoom() {
			t.Fatal("a store notification landed the room before OpenTimeline returned")
		}
	}
	close(release)
	waitUntil(t, app, "room landed", v.IsRestored)
	checkLanding()
	v.SyncFromStore(nil)
	checkLanding()
	st.WithRLock(func(s *state.Store) {
		if pos := s.ReadPositions[rid]; pos.EventID != target {
			t.Fatalf("restore advanced the read marker to %q", pos.EventID)
		}
	})
}

// startPendingRestore enters rid, whose entry waits for OpenTimeline.
func startPendingRestore(t *testing.T, a *App, rid id.RoomID) *nsgotest.App {
	t.Helper()
	v := a.chatView
	// Drive Store notifications manually so they cannot race the UI Post.
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.selectedRoom = core.NewSignal(cx, rid)
		a.highlightedEvent = core.NewSignal[id.EventID](cx, "")
		v.BindSignals(cx)
		v.OnLayout(cx, core.Bounds{Size: core.Size{Width: 800, Height: 600}})
		return core.View{}
	})
	v.SyncFromStore(nil)
	if !v.IsLoadingRoom() || !v.IsEmpty() {
		t.Fatalf("exposed the 30-message tail: loading=%v rows=%d", v.IsLoadingRoom(), v.modelSig.GetUntracked().Len())
	}
	return app
}

func TestChatEntrySwitchCancelsItsLoad(t *testing.T) {
	t.Parallel()
	a, st, rid, t0 := newMarkerOutsideWindowApp(t)
	v := a.chatView
	cancelled := make(chan struct{})
	loadingServiceFor(a).OpenTimelineFn = func(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
		<-ctx.Done()
		if req.RoomID != rid {
			return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Err: ctx.Err()}
		}
		// A late window must not land in the room switched to.
		var session uint64
		st.WithLock(func(s *state.Store) {
			session = s.SetFocusedTimelineLocked(rid, mxmodel.MainPaneID, &state.FocusedTimeline{
				TargetEventID: "$f9", Messages: unreadTestMessages(rid, "f", t0, 0, 40),
			})
		})
		close(cancelled)
		return mxmodel.TimelineOpenResult{RoomID: rid, Session: session, Branch: mxmodel.TimelineLandUnreadDivider, ResolvedEventID: "$f9", ExactMatch: true}
	}
	app := startPendingRestore(t, a, rid)
	other := id.RoomID("!other:example.org")
	a.selectedRoom.Set(other)
	v.SyncFromStore(nil)
	select {
	case <-cancelled:
	case <-time.After(uiWaitLimit):
		t.Fatal("switching rooms did not cancel the entry's load")
	}
	for range 4 {
		app.Advance(0)
	}
	if v.roomID != other || v.IsFocused() || v.lastPin != nil || a.highlightedEvent.GetUntracked() != "" {
		t.Fatalf("late entry result after a switch: room=%s focused=%v pin=%+v", v.roomID, v.IsFocused(), v.lastPin)
	}
}
