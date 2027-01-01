// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"crychic/internal/hicli/database"
	"crychic/internal/hicli/jsoncmd"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/msc"
	"crychic/internal/state"
)

// Keep the real sync request in flight until a subscription change cancels it.
type slidingRequests chan *http.Request

func (requests slidingRequests) RoundTrip(r *http.Request) (*http.Response, error) {
	select {
	case requests <- r:
		<-r.Context().Done()
	case <-r.Context().Done():
	}
	return nil, r.Context().Err()
}

func (requests slidingRequests) expect(t *testing.T, want ...id.RoomID) *http.Request {
	t.Helper()
	select {
	case r := <-requests:
		var req struct {
			Rooms map[id.RoomID]jsontext.Value `json:"room_subscriptions"`
		}
		if err := json.UnmarshalRead(r.Body, &req); err != nil {
			t.Fatalf("%s: %v", r.URL.Path, err)
		}
		if got := slices.Sorted(maps.Keys(req.Rooms)); !slices.Equal(got, want) {
			t.Fatalf("%s subscriptions = %v, want %v", r.URL.Path, got, want)
		}
		return r
	case <-time.After(3 * time.Second):
		t.Fatalf("no sliding sync request for %v", want)
		return nil
	}
}

func TestRoomViewSubscriptions(t *testing.T) {
	t.Parallel()
	const a, b = id.RoomID("!a:x"), id.RoomID("!b:x")
	s := newHicliTestService(t, http.NotFoundHandler())
	requests := make(slidingRequests)
	s.client.Client.Client = &http.Client{Transport: requests}
	s.client.Client.SpecVersions = &mautrix.RespVersions{UnstableFeatures: map[string]bool{msc.SlidingSyncFeature.UnstableFlag: true}}
	s.client.Crypto = nil
	s.client.VerificationState.IsVerified = true
	s.client.MarkPresenceUnsupported()
	s.SetActiveSpace("!space:x")
	s.SetActiveRoom(b)
	pane := mxmodel.RoomView{PaneID: "other", RoomID: a, Visible: true, Reading: true}
	s.SetRoomView(pane)
	go s.client.Sync()
	defer s.client.PauseSync()
	both := requests.expect(t, a, b)
	s.SetRoomView(pane)
	s.SetActiveRoom(b)
	if s.ActiveRoom() != a || both.Context().Err() != nil {
		t.Fatal("unchanged views stole reading priority or interrupted sync")
	}
	pane.RoomID = b
	s.SetRoomView(pane)
	same := requests.expect(t, b)
	s.SetActiveRoom("")
	if !s.roomViews().openRooms[b] || same.Context().Err() != nil || s.ActiveSpace() != "!space:x" {
		t.Fatal("closing main lost the other pane's pin, subscription or space")
	}
	pane.Visible = false
	s.SetRoomView(pane)
	requests.expect(t)
	if !s.roomViews().openRooms[b] || s.ActiveRoom() != "" {
		t.Fatal("hidden pane must stay pinned without reading priority")
	}
	s.ClearRoomView(pane.PaneID)
	if len(s.roomViews().openRooms) != 0 {
		t.Fatal("last pane left a pin")
	}
}

func TestOpenRoomsRetainSyncUpdates(t *testing.T) {
	t.Parallel()
	s := newHicliTestService(t, http.NotFoundHandler())
	rooms := map[id.RoomID]*jsoncmd.SyncRoom{}
	for i, rid := range []id.RoomID{"!a:x", "!b:x", "!closed:x"} {
		if i < 2 {
			s.SetRoomView(mxmodel.RoomView{PaneID: string(rid), RoomID: rid, Visible: true})
		}
		sr := &jsoncmd.SyncRoom{Meta: &database.Room{ID: rid}}
		for j := 1; j <= maxInactiveTimelineMsgs+1; j++ {
			row := database.EventRowID(i*100 + j)
			ev := &database.Event{RowID: row, RoomID: rid, ID: id.EventID(fmt.Sprintf("$%d", row)), Sender: inviteSelf, Type: "m.room.message", Content: jsontext.Value(`{"msgtype":"m.text","body":"hi"}`)}
			sr.Events = append(sr.Events, ev)
			sr.Timeline = append(sr.Timeline, database.TimelineRowTuple{Event: row, Timeline: database.TimelinePos{Seq: int64(j)}})
		}
		rooms[rid] = sr
	}
	s.applySyncComplete(&jsoncmd.SyncComplete{Rooms: rooms})
	s.store.WithRLock(func(st *state.Store) {
		for rid := range rooms {
			want := maxInactiveTimelineMsgs + 1
			if rid == "!closed:x" {
				want--
			}
			if got := len(st.Timelines[rid]); got != want {
				t.Errorf("%s has %d messages, want %d", rid, got, want)
			}
		}
	})
}

func TestClearAllHistoryRestoresOpenRoomsReadingFirst(t *testing.T) {
	t.Parallel()
	const a, b = id.RoomID("!a:x"), id.RoomID("!b:x")
	pages := make(chan id.RoomID, 3)
	s := newHicliTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/messages") {
			http.NotFound(w, r)
			return
		}
		parts := strings.Split(r.URL.Path, "/")
		rid := id.RoomID(parts[len(parts)-2])
		pages <- rid
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"chunk":[{"type":"m.room.message","event_id":"$%s","room_id":%q,"sender":"@alice:x","origin_server_ts":42,"content":{"msgtype":"m.text","body":"restored"}}]}`, rid, rid)
	}))
	s.client.MarkPresenceUnsupported()
	for _, rid := range []id.RoomID{a, b} {
		if err := s.client.DB.Room.CreateRow(t.Context(), rid); err != nil {
			t.Fatal(err)
		}
		if err := s.client.DB.Room.Update(t.Context(), &database.Room{ID: rid, HasMemberList: true}); err != nil {
			t.Fatal(err)
		}
		s.store.Rooms[rid] = &state.Room{ID: rid}
		s.SetRoomView(mxmodel.RoomView{PaneID: string(rid), RoomID: rid, Visible: rid == b, Reading: rid == b})
		s.openRoom(rid)
	}
	s.timeline.search.ctx = t.Context()
	s.timeline.search.queue = []id.RoomID{a, b}
	if next, ok := s.nextHistorySearch(t.Context()); !ok || next != b {
		t.Fatalf("first search = %s, want %s", next, b)
	}
	if _, err := s.ClearAllHistory(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []id.RoomID{b, a} {
		select {
		case got := <-pages:
			if got != want {
				t.Fatalf("restore %s, want %s", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("did not reload %s", want)
		}
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		var restored bool
		s.store.WithRLock(func(st *state.Store) { restored = len(st.Timelines[a]) == 1 && len(st.Timelines[b]) == 1 })
		if restored {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("open timelines did not recover")
}

func TestVisibleRoomAvatarBudget(t *testing.T) {
	t.Parallel()
	s := NewLocalService(state.NewStore())
	s.SetActiveRoom("!a:x")
	s.SetRoomView(mxmodel.RoomView{PaneID: "other", RoomID: "!b:x", Visible: true, Reading: true})
	for i := range maxAvatarCandidates {
		for _, rid := range []id.RoomID{"!a:x", "!b:x"} {
			uri := id.ContentURIString(fmt.Sprintf("mxc://x/%s-%d", rid, i))
			s.store.Timelines[rid] = append(s.store.Timelines[rid], &state.Message{SenderAvatarMXC: uri})
		}
	}
	v := s.roomViews()
	got := s.visibleAvatarMXCs(v.readingFirst(v.visibleRooms))
	if len(got) != maxAvatarCandidates || got[0] != s.store.Timelines["!b:x"][maxAvatarCandidates-1].SenderAvatarMXC || got[1] != s.store.Timelines["!a:x"][maxAvatarCandidates-1].SenderAvatarMXC {
		t.Fatalf("avatar batch = %v", got)
	}
}
