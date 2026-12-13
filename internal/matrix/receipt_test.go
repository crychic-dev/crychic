// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/config"
	"pingwink/internal/state"
)

type receiptCall struct {
	path string
	body map[string]any
}

func receiveCall(t *testing.T, calls <-chan receiptCall) receiptCall {
	t.Helper()
	select {
	case call := <-calls:
		return call
	case <-time.After(3 * time.Second):
		t.Fatal("no receipt")
	}
	return receiptCall{}
}

func receiptService(t *testing.T, respond func(http.ResponseWriter, receiptCall)) *Service {
	t.Helper()
	s := newFocusedTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := receiptCall{path: r.Method + " " + r.URL.Path}
		if err := json.NewDecoder(r.Body).Decode(&call.body); err != nil {
			t.Error(err)
		}
		respond(w, call)
	}))
	s.serverCaps = parseServerCapabilities(nil, nil, &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}})
	s.SetPrefsStore(config.NewPrefsStore("", config.DefaultPreferences()))
	s.store.WithLock(func(st *state.Store) {
		r := st.Rooms[paginateRoom]
		r.UnreadMessages, r.UnreadMainMessages, r.UnreadNotifs, r.UnreadHighlights = 5, 2, 4, 2
		st.SetThreadUnreadLocked(paginateRoom, map[id.EventID]state.UnreadCounts{
			"$m9": {Messages: 2, Notifications: 2, Highlights: 1}, "$other": {Messages: 1, Notifications: 1},
		})
	})
	return s
}

func TestOverlappingReadingReceipts(t *testing.T) {
	const room = paginateRoom
	calls := make(chan receiptCall, 3)
	release := make(chan struct{})
	s := receiptService(t, func(w http.ResponseWriter, c receiptCall) {
		calls <- c
		if c.body["thread_id"] == "main" {
			<-release
		}
		_, _ = w.Write([]byte("{}"))
	})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	a := s.CurrentSignIn()
	s.store.WithLock(func(st *state.Store) {
		st.ReadPositions[room] = state.ReadPosition{EventID: "$m10"}
		st.OpenThreadLocked(room, "$m9")
		st.UpsertThreadMessageLocked(room, &state.Message{RoomID: room, EventID: "$reply", ThreadRoot: "$m9", Sender: "@bob:example.org", Timestamp: time.UnixMilli(1700000012000)})
	})
	changed := make(chan struct{}, 3)
	s.onChange = func() { changed <- struct{}{} }
	for _, pair := range [][2]id.EventID{{"", "$m10"}, {"$m9", "$reply"}} {
		v := s.store.BindTimeline(state.TimelineTarget{Room: room, Thread: pair[0]})
		a.RecordReading(v, v.Snapshot(nil), state.Reading{Through: pair[1], End: true})
		receiveCall(t, calls)
	}
	for _, left := range []int{3, 1} {
		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			s.store.WithRLock(func(st *state.Store) {
				t.Fatalf("missing independent acknowledgment: %+v, want %d unread", st.UnreadStateLocked(room), left)
			})
		}
		s.store.WithRLock(func(st *state.Store) {
			if st.Rooms[room].UnreadMessages != left {
				t.Fatal(st.UnreadStateLocked(room))
			}
		})
		if left == 3 {
			close(release)
		}
	}
}

func TestUnscopedReading(t *testing.T) {
	s := receiptService(t, func(w http.ResponseWriter, c receiptCall) { t.Errorf("unexpected whole-room fallback: %v", c) })
	a := s.CurrentSignIn()
	s.store.WithLock(func(st *state.Store) {
		st.OpenThreadLocked(paginateRoom, "$m9")
		st.UpsertThreadMessageLocked(paginateRoom, &state.Message{RoomID: paginateRoom, EventID: "$reply", ThreadRoot: "$m9", Sender: "@bob:example.org"})
	})
	for _, versions := range []*mautrix.RespVersions{nil, {Versions: []mautrix.SpecVersion{mautrix.SpecV11}}} {
		s.serverCaps = parseServerCapabilities(nil, nil, versions)
		for _, pair := range [][2]id.EventID{{"", "$m10"}, {"$m9", "$reply"}} {
			v := s.store.BindTimeline(state.TimelineTarget{Room: paginateRoom, Thread: pair[0]})
			a.RecordReading(v, v.Snapshot(nil), state.Reading{Through: pair[1], End: true})
		}
		s.store.WithRLock(func(st *state.Store) {
			if st.ReadPositions[paginateRoom].EventID != "$m10" || st.Rooms[paginateRoom].UnreadMessages != 5 || len(a.receipts) != 0 {
				t.Fatal("scope fallback or lost local progress")
			}
		})
	}
}

func TestReadingReceipts(t *testing.T) {
	const room = paginateRoom
	calls := make(chan receiptCall, 8)
	s := receiptService(t, func(w http.ResponseWriter, c receiptCall) {
		calls <- c
		_, _ = w.Write([]byte("{}"))
	})
	a := s.CurrentSignIn()
	v := s.store.BindTimeline(state.TimelineTarget{Room: room})
	snap := v.Snapshot(nil)
	stored := func() state.ReadPosition {
		s.FlushReadPositions()
		values, err := loadReadPositionsDB(t.Context(), s.sqlDB)
		if err != nil {
			t.Fatal(err)
		}
		return values[room]
	}
	p := state.Reading{Anchor: "$m9", Offset: -13.5}
	a.RecordReading(v, snap, p)
	if got := stored(); got.EventID != "" || got.ScrollAnchorID != "$m9" || got.ScrollAnchorOffset != -13.5 {
		t.Fatal("anchor", got)
	}
	p.Through = "$m10"
	a.RecordReading(v, snap, p)
	p.Through = "$m9"
	a.RecordReading(v, snap, p)
	if got := stored(); got.EventID != "$m10" || got.ScrollAnchorOffset != -13.5 || len(calls) > 0 {
		t.Fatal("progress", got)
	}
	changed := make(chan struct{}, 8)
	s.onChange = func() { changed <- struct{}{} }
	wait := func() {
		t.Helper()
		select {
		case <-changed:
		case <-time.After(3 * time.Second):
			t.Fatal("no unread update")
		}
	}
	p.Through, p.End = "$m10", true
	a.RecordReading(v, snap, p)
	a.RecordReading(v, snap, p)
	call := receiveCall(t, calls)
	if call.path != "POST /_matrix/client/v3/rooms/!p:example.org/receipt/m.read/$m10" || len(call.body) != 1 || call.body["thread_id"] != "main" {
		t.Fatal(call)
	}
	wait()
	if got := stored(); got.EventID != "$m10" || got.ScrollAnchorID != "" {
		t.Fatal("caught up", got)
	}
	s.store.WithLock(func(st *state.Store) {
		u := st.UnreadStateLocked(room)
		if u.Main != 0 || u.Counts != (state.UnreadCounts{Messages: 3, Notifications: 3, Highlights: 1}) {
			t.Fatal(u)
		}
		st.OpenThreadLocked(room, "$m9")
		st.UpsertThreadMessageLocked(room, &state.Message{RoomID: room, EventID: "$reply", ThreadRoot: "$m9", Sender: "@bob:example.org", Timestamp: time.UnixMilli(1700000012000)})
	})
	s.prefs.Update(func(p *config.Preferences) { p.PrivateReadReceipts = true })
	v = s.store.BindTimeline(state.TimelineTarget{Room: room, Thread: "$m9"})
	snap = v.Snapshot(nil)
	a.RecordReading(v, snap, state.Reading{Through: "$m9", End: true})
	a.RecordReading(v, snap, state.Reading{Through: "$reply", End: true})
	call = receiveCall(t, calls)
	if call.path != "POST /_matrix/client/v3/rooms/!p:example.org/receipt/m.read.private/$reply" || len(call.body) != 1 || call.body["thread_id"] != "$m9" {
		t.Fatal(call)
	}
	wait()
	s.store.WithRLock(func(st *state.Store) {
		u := st.UnreadStateLocked(room)
		if u.Counts != (state.UnreadCounts{Messages: 1, Notifications: 1}) || len(st.ThreadUnread[room]) != 1 || st.ThreadUnread[room]["$other"].Messages != 1 {
			t.Fatal(u)
		}
	})
	if got := stored(); got.EventID != "$m10" || got.ScrollAnchorID != "" || len(calls) > 0 {
		t.Fatal("thread", got)
	}
}
