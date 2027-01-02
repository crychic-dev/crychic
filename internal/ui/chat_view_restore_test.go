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
	app := startPendingRestore(t, a, rid)
	st.WithLock(func(s *state.Store) {
		partial := unreadTestMessages(rid, "p", t0.Add(time.Hour), 0, 20)
		s.Timelines[rid] = append(partial, s.Timelines[rid]...)
		s.TimelineRev[rid]++
	})
	v.SyncFromStore(nil)
	if v.IsRestoredSig() || v.model.IndexByEventID("$p0") < 0 {
		t.Fatal("partial backfill must update the hidden timeline without landing")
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
		if !v.IsRestoredSig() || model.IndexByEventID(target) < 0 || model.Source.FocusedSession != session || v.IsFocused() != focused {
			t.Fatalf("restored=%v target row=%d session=%d (want %d) focused=%v", v.IsRestoredSig(), model.IndexByEventID(target), model.Source.FocusedSession, session, v.IsFocused())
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
		if v.IsRestoredSig() {
			checkLanding()
		}
	}
	app.Advance(0)
	checkLanding()
	v.SyncFromStore(nil)
	checkLanding()
	st.WithRLock(func(s *state.Store) {
		if pos := s.ReadPositions[rid]; pos.EventID != target {
			t.Fatalf("restore advanced the read marker to %q", pos.EventID)
		}
	})
}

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
	loaded := make(chan context.Context, 1)
	v.focusReadMarkerFn = func(ctx context.Context, room id.RoomID, marker id.EventID) (id.EventID, bool) {
		loaded <- ctx
		return marker, true
	}
	v.SyncFromStore(nil)
	if v.IsRestoredSig() || v.pendingFocus.target != "$f9" {
		t.Fatalf("exposed the 30-message tail or lost the target: restored=%v focus=%+v", v.IsRestoredSig(), v.pendingFocus)
	}
	// loadJump cancels its context after queueing the callback.
	select {
	case ctx := <-loaded:
		select {
		case <-ctx.Done():
		case <-time.After(uiWaitLimit):
			t.Fatal("focus callback not queued")
		}
	case <-time.After(uiWaitLimit):
		t.Fatal("focus loader not called")
	}
	return app
}

func TestChatRestoreInterruptedBeforeNotification(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"drag", "page", "switch"} {
		t.Run(action, func(t *testing.T) {
			a, st, rid, t0 := newMarkerOutsideWindowApp(t)
			v := a.chatView
			app := startPendingRestore(t, a, rid)
			st.WithLock(func(s *state.Store) {
				s.SetFocusedTimelineLocked(rid, mxmodel.MainPaneID, &state.FocusedTimeline{
					TargetEventID: "$f9", Messages: unreadTestMessages(rid, "f", t0, 0, 40),
				})
			})
			switch action {
			case "drag":
				v.OnDragStart(rid)
				v.OnDragEnd(rid, core.ScrollEvent{})
			case "page":
				v.PageScroll(nil, -1)
			case "switch":
				rid = "!other:example.org"
				a.selectedRoom.Set(rid)
				v.ResetForRoom(rid)
			}
			app.Advance(0)
			v.SyncFromStore(nil)
			if v.roomID != rid || !v.IsRestoredSig() || v.IsFocused() || v.lastPin != nil || a.highlightedEvent.GetUntracked() != "" {
				t.Fatalf("late restore after %s: room=%s restored=%v focused=%v pin=%+v", action, v.roomID, v.IsRestoredSig(), v.IsFocused(), v.lastPin)
			}
		})
	}
}
