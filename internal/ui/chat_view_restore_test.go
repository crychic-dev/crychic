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

	"crychic/internal/matrix"
	"crychic/internal/state"
)

func TestChatRestoreAfterHistoryLoad(t *testing.T) {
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
	if anchor {
		st.WithLock(func(s *state.Store) {
			pos := s.ReadPositions[rid]
			pos.ScrollAnchorID, pos.ScrollAnchorOffset = target, 14
			s.ReadPositions[rid] = pos
		})
	}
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
	if v.IsRestoredSig() || v.pendingFocus.target != target {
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
	var session uint64
	st.WithLock(func(s *state.Store) {
		older := unreadTestMessages(rid, "f", t0, 0, 40)
		if focused {
			session = s.SetFocusedTimelineLocked(rid, matrix.MainPaneID, &state.FocusedTimeline{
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
}
