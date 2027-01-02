// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"time"

	"crychic/internal/hicli/database"
	"crychic/internal/hicli/jsoncmd"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestAdvanceReadPositionAtBottomClearsHighlights(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!r:example.org")
	msg := &state.Message{EventID: "$e", RoomID: rid}
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{ID: rid, UnreadMessages: 2, UnreadNotifs: 1, UnreadHighlights: 1}
		s.Timelines[rid] = []*state.Message{msg}
	})
	svc := &Service{store: st}
	svc.AdvanceReadPosition(context.Background(), rid, mxmodel.MainPaneID, msg, true)
	var r state.Room
	st.WithRLock(func(s *state.Store) { r = *s.Rooms[rid] })
	if r.IsUnread() || r.UnreadHighlights != 0 {
		t.Fatalf("unread state left after reading to bottom: %+v", r)
	}
}

func TestRoomEntryReadKeepsThreadUnread(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rid := id.RoomID("!r:example.org")
	svc := newHicliTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{}"))
	}))
	svc.store.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{
			ID:                 rid,
			UnreadMessages:     5,
			UnreadNotifs:       1,
			UnreadMainMessages: 2,
			MarkedUnread:       true,
			TimelineHydrated:   true,
		}
		s.Timelines[rid] = []*state.Message{{EventID: "$e", RoomID: rid}}
		s.ReadPositions[rid] = state.ReadPosition{EventID: "$e"}
		s.SetThreadUnreadLocked(rid, map[id.EventID]state.UnreadCounts{"$root": {Messages: 3}}, map[id.EventID]bool{"$root": true})
	})
	got := svc.OpenTimeline(ctx, mxmodel.TimelineOpenRequest{
		RoomID:      rid,
		PaneID:      mxmodel.MainPaneID,
		Kind:        mxmodel.TimelineEntryDefault,
		FocusedPane: true,
	})
	if got.Err != nil || !got.MarkReadOnLand || got.MarkReadEventID != "$e" {
		t.Fatalf("OpenTimeline = %+v, want MarkReadOnLand at $e", got)
	}
	var latest *state.Message
	svc.store.WithRLock(func(s *state.Store) {
		if idx := s.MessageIndexLocked(rid, got.MarkReadEventID); idx >= 0 {
			latest = s.Timelines[rid][idx]
		}
	})
	svc.AdvanceReadPosition(ctx, rid, mxmodel.MainPaneID, latest, true)
	var r state.Room
	svc.store.WithRLock(func(s *state.Store) { r = *s.Rooms[rid] })
	if r.UnreadMessages != 3 || r.UnreadNotifs != 0 || r.UnreadMainMessages != 0 || r.MarkedUnread {
		t.Fatalf("entering the room left %+v, want only the thread's 3 unread", r)
	}
}

func TestSyncFullyReadMarkerAdvancesReadPosition(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!r:example.org")
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{ID: rid}
		for i, evID := range []id.EventID{"$a", "$b", "$c"} {
			s.Timelines[rid] = append(s.Timelines[rid], &state.Message{EventID: evID, RoomID: rid, Timestamp: t0.Add(time.Duration(i) * time.Minute)})
		}
		s.ReadPositions[rid] = state.ReadPosition{EventID: "$a", Timestamp: t0, ScrollAnchorID: "$a", ScrollAnchorOffset: 13}
	})
	svc := &Service{roomState: testRoomState(nil), store: st}
	syncMarker := func(evID id.EventID) state.ReadPosition {
		svc.applySyncComplete(&jsoncmd.SyncComplete{Rooms: map[id.RoomID]*jsoncmd.SyncRoom{
			rid: {AccountData: map[event.Type]*database.AccountData{
				event.AccountDataFullyRead: {Content: jsontext.Value(`{"event_id":"` + string(evID) + `"}`)},
			}},
		}})
		var pos state.ReadPosition
		st.WithRLock(func(s *state.Store) { pos = s.ReadPositions[rid] })
		return pos
	}
	if got := syncMarker("$c"); got.EventID != "$c" || got.ScrollAnchorID != "$a" || got.ScrollAnchorOffset != 13 || !got.Timestamp.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("after newer marker: %+v, want $c at its timestamp", got)
	}
	if got := syncMarker("$b"); got.EventID != "$c" {
		t.Fatalf("older marker moved the read position back to %q", got.EventID)
	}
}

func TestUntimedSyncMarkerNeedsConfirmedLiveEnd(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	receipts := make(chan id.EventID, 1)
	svc := newOpenTimelineService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/read_markers") {
			var body map[string]id.EventID
			if err := json.UnmarshalRead(r.Body, &body); err != nil {
				t.Error(err)
			}
			select {
			case receipts <- body["m.fully_read"]:
			default:
				t.Error("duplicate read receipt")
			}
		}
		_, _ = w.Write([]byte("{}"))
	}))
	live := openTimelineLive("$older", "$latest")
	svc.store.WithLock(func(st *state.Store) {
		st.Timelines[paginateRoom] = live
		st.Rooms[paginateRoom].UnreadMainMessages = 475
		st.Rooms[paginateRoom].UnreadMessages = 475
	})
	svc.adoptReadMarkers(map[id.RoomID]id.EventID{paginateRoom: "$outside"})
	svc.SetScrollAnchor(paginateRoom, mxmodel.MainPaneID, "$anchor", 11, false)
	svc.adoptReadMarkers(map[id.RoomID]id.EventID{paginateRoom: "$older"})
	if svc.AdvanceReadPosition(ctx, paginateRoom, "other", live[0], true) || svc.AdvanceReadPosition(ctx, paginateRoom, "other", live[1], false) {
		t.Fatal("a stale or partial viewport advanced an unplaced marker")
	}
	svc.store.WithRLock(func(st *state.Store) {
		if pos := st.ReadPositions[paginateRoom]; pos.EventID != "$outside" || !pos.Timestamp.IsZero() {
			t.Fatalf("unplaced sync marker changed: %+v", pos)
		}
	})
	if !svc.AdvanceReadPosition(ctx, paginateRoom, "other", live[1], true) {
		t.Fatal("live bottom did not advance the unplaced marker")
	}
	select {
	case got := <-receipts:
		if got != "$latest" {
			t.Fatalf("receipt = %q, want $latest", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no read receipt at the live bottom")
	}
	svc.adoptReadMarkers(map[id.RoomID]id.EventID{paginateRoom: "$outside"})
	svc.store.WithRLock(func(st *state.Store) {
		if pos := st.ReadPositions[paginateRoom]; pos.EventID != "$latest" || pos.ScrollAnchorID != "$anchor" || st.Rooms[paginateRoom].IsUnread() {
			t.Fatalf("late sync or second pane changed progress: %+v", pos)
		}
	})
}

func TestReadPositionSharedProgressPreservesMainViewport(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, _ := openMatrixTestDB(t, t.TempDir()+"/matrix.db")
	svc := &Service{store: state.NewStore(), sqlDB: db}
	const room id.RoomID = "!r:example.org"
	old, newer := &state.Message{EventID: "$old", Timestamp: time.Unix(1, 0)}, &state.Message{EventID: "$new", Timestamp: time.Unix(2, 0)}
	svc.store.WithTrackedLock(func(st *state.Store) {
		st.Account.UserID = "@alice:example.org"
		st.Rooms[room] = &state.Room{ID: room, UnreadMessages: 2, UnreadMainMessages: 2}
		st.Timelines[room] = []*state.Message{old, newer}
	})
	if !svc.SetScrollAnchor(room, mxmodel.MainPaneID, old.EventID, 11, false) || svc.SetScrollAnchor(room, "other", "", 0, true) {
		t.Fatal("only main owns anchor")
	}
	if !svc.AdvanceReadPosition(ctx, room, "other", newer, true) || svc.AdvanceReadPosition(ctx, room, "other", old, true) {
		t.Fatal("read position regressed")
	}
	svc.store.WithRLock(func(st *state.Store) {
		if st.Rooms[room].IsUnread() || st.ReadPositions[room].ScrollAnchorID != "$old" {
			t.Fatal("read progress changed the viewport or left unread messages")
		}
	})
	svc.FlushReadPositions()
	loaded, err := loadReadPositionsDB(ctx, db)
	if got := loaded[room]; err != nil || got.EventID != "$new" || got.ScrollAnchorID != "$old" || got.ScrollAnchorOffset != 11 {
		t.Fatalf("reloaded=%+v, err=%v", got, err)
	}
}
