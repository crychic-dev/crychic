// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"crychic/internal/hicli/database"
	"crychic/internal/hicli/jsoncmd"

	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

const (
	openTimelineSender    = id.UserID("@bob:example.org")
	openTimelineEmptyRoom = id.RoomID("!empty:example.org")
)

// openTimelineServer records every request. It serves /context only for the
// events in contexts and answers M_NOT_FOUND for the rest.
type openTimelineServer struct {
	mu        sync.Mutex
	requests  []string
	contexts  map[id.EventID]map[string]any
	onContext func(id.EventID)
}

func (f *openTimelineServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	path := r.URL.Path
	last := id.EventID(path[strings.LastIndex(path, "/")+1:])
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+path)
	hook, resp, known := f.onContext, f.contexts[last], f.contexts[last] != nil
	f.mu.Unlock()
	encode := func(v any) { _ = json.MarshalEncode(jsontext.NewEncoder(w), v) }
	switch {
	case strings.Contains(path, "/context/"):
		if hook != nil {
			hook(last)
		}
		if !known {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"errcode":"M_NOT_FOUND","error":"Event not found"}`))
			return
		}
		encode(resp)
	case strings.HasSuffix(path, "/messages"):
		encode(map[string]any{"start": r.URL.Query().Get("from"), "chunk": []map[string]any{}})
	case strings.HasSuffix(path, "/members"):
		encode(map[string]any{"chunk": []map[string]any{{
			"type": "m.room.member", "state_key": openTimelineSender, "event_id": "$member", "room_id": paginateRoom,
			"sender": openTimelineSender, "origin_server_ts": openTimelineTime(0).UnixMilli(),
			"content": map[string]any{"membership": "join", "displayname": "Bob"},
		}}})
	case strings.Contains(path, "/event/"):
		encode(focusedTestMessage(last, 1))
	case strings.Contains(path, "/presence/"):
		encode(map[string]any{"presence": "online"})
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errcode":"M_UNRECOGNIZED","error":"unexpected"}`))
	}
}

func (f *openTimelineServer) setContextHook(hook func(id.EventID)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onContext = hook
}

func (f *openTimelineServer) count(fragment string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, req := range f.requests {
		if strings.Contains(req, fragment) {
			n++
		}
	}
	return n
}

// timelineCalls counts the requests that fetch history or event context.
func (f *openTimelineServer) timelineCalls() int {
	return f.count("/context/") + f.count("/messages")
}

func openTimelineTime(sec int) time.Time {
	return time.UnixMilli(1700000000000).Add(time.Duration(sec) * time.Second)
}

func openTimelineEvent(eventID id.EventID, sec int) *database.Event {
	return &database.Event{
		RoomID:    paginateRoom,
		ID:        eventID,
		Sender:    openTimelineSender,
		Type:      event.EventMessage.Type,
		Timestamp: jsontime.UM(openTimelineTime(sec)),
		Content:   jsontext.Value(fmt.Sprintf(`{"msgtype":"m.text","body":%q}`, string(eventID))),
		Unsigned:  jsontext.Value("{}"),
	}
}

// openTimelineRange returns the messages $c<from> up to $c<to-1>.
func openTimelineRange(from, to int) []*database.Event {
	out := make([]*database.Event, 0, to-from)
	for i := from; i < to; i++ {
		out = append(out, openTimelineEvent(id.EventID(fmt.Sprintf("$c%d", i)), i))
	}
	return out
}

func openTimelineLive(ids ...id.EventID) []*state.Message {
	out := make([]*state.Message, 0, len(ids))
	for i, eventID := range ids {
		out = append(out, &state.Message{EventID: eventID, RoomID: paginateRoom, Sender: openTimelineSender, Timestamp: openTimelineTime(i), Body: string(eventID)})
	}
	return out
}

func newOpenTimelineService(t *testing.T, hs http.Handler) *Service {
	t.Helper()
	svc := newHicliTestService(t, hs)
	if err := svc.client.DB.Room.CreateRow(t.Context(), paginateRoom); err != nil {
		t.Fatalf("create room: %v", err)
	}
	svc.store.WithLock(func(st *state.Store) {
		st.Account.UserID = inviteSelf
		st.Rooms[paginateRoom] = &state.Room{ID: paginateRoom}
	})
	return svc
}

// seedOpenTimeline stores evts as one chunk of matrix.db, after a gap when
// gap is set.
func seedOpenTimeline(t *testing.T, svc *Service, gap string, evts ...*database.Event) []database.TimelineRowTuple {
	t.Helper()
	ctx := t.Context()
	rows := make([]database.EventRowID, 0, len(evts))
	for _, ev := range evts {
		row, err := svc.client.DB.Event.Upsert(ctx, ev)
		if err != nil {
			t.Fatalf("upsert %s: %v", ev.ID, err)
		}
		rows = append(rows, row)
	}
	var tuples []database.TimelineRowTuple
	var err error
	if gap != "" {
		tuples, err = svc.client.DB.Timeline.AppendWithGap(ctx, paginateRoom, gap, rows)
	} else {
		tuples, err = svc.client.DB.Timeline.Append(ctx, paginateRoom, rows)
	}
	if err != nil {
		t.Fatalf("append timeline: %v", err)
	}
	return tuples
}

func openTimelineRequest(paneID string) mxmodel.TimelineOpenRequest {
	return mxmodel.TimelineOpenRequest{RoomID: paginateRoom, PaneID: paneID, FocusedPane: paneID == mxmodel.MainPaneID}
}

func openTimelineJump(target id.EventID) mxmodel.TimelineOpenRequest {
	req := openTimelineRequest(mxmodel.MainPaneID)
	req.Kind, req.TargetEventID = mxmodel.TimelineEntryEvent, target
	return req
}

func openTimelinePaneAnchor(paneID string, anchor id.EventID, offset float32) mxmodel.TimelineOpenRequest {
	req := openTimelineRequest(paneID)
	req.UsePaneAnchor, req.SavedAnchorID, req.SavedAnchorOffset = true, anchor, offset
	return req
}

func openTimelineLiveIDs(svc *Service, roomID id.RoomID) []id.EventID {
	var out []id.EventID
	svc.store.WithRLock(func(st *state.Store) {
		for _, m := range st.Timelines[roomID] {
			out = append(out, m.EventID)
		}
	})
	return out
}

func openTimelineFocused(svc *Service, paneID string) *state.FocusedTimeline {
	var ft *state.FocusedTimeline
	svc.store.WithRLock(func(st *state.Store) { ft = st.FocusedTimelines[paginateRoom][paneID] })
	return ft
}

func openTimelineHydrated(svc *Service, roomID id.RoomID) bool {
	var hydrated bool
	svc.store.WithRLock(func(st *state.Store) {
		if r := st.TimelineRoomLocked(roomID); r != nil {
			hydrated = r.TimelineHydrated
		}
	})
	return hydrated
}

func evictOpenTimelineRoom(svc *Service, roomID id.RoomID) {
	svc.view.mu.Lock()
	defer svc.view.mu.Unlock()
	svc.evictInactiveRoomsLocked([]id.RoomID{roomID})
}

func waitOpenTimeline(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func TestOpenTimelineHydratedRAMSkipsDatabaseAndServer(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	seedOpenTimeline(t, svc, "", openTimelineEvent("$db", 9))
	svc.store.WithLock(func(st *state.Store) {
		st.Rooms[paginateRoom].TimelineHydrated = true
		st.Timelines[paginateRoom] = openTimelineLive("$a", "$b", "$c")
		st.ReadPositions[paginateRoom] = state.ReadPosition{EventID: "$c", ScrollAnchorID: "$b", ScrollAnchorOffset: 12}
	})

	got := svc.OpenTimeline(t.Context(), openTimelineRequest(mxmodel.MainPaneID))
	if got.Err != nil || got.Branch != mxmodel.TimelineLandSavedAnchor || got.ResolvedEventID != "$b" || !got.ExactMatch || got.AnchorOffset != 12 || got.Session != 0 {
		t.Fatalf("landing = %+v, want saved anchor $b at 12 in live", got)
	}
	if ids := eventIDStrings(openTimelineLiveIDs(svc, paginateRoom)); strings.Join(ids, ",") != "$a,$b,$c" {
		t.Fatalf("live = %v, a RAM hit must not read SQLite", ids)
	}
	svc.store.WithRLock(func(st *state.Store) {
		if st.MembersRev[paginateRoom] != 0 || st.PinnedMessages[paginateRoom] != nil {
			t.Fatal("a RAM hit loaded room state from SQLite")
		}
	})
	if n := hs.count("/rooms/"); n != 0 {
		t.Fatalf("%d room requests, want none", n)
	}
}

func TestOpenTimelineEvictedTailHydratesFromSQLite(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	ctx := t.Context()
	seedOpenTimeline(t, svc, "", openTimelineRange(0, 100)...)

	if got := svc.OpenTimeline(ctx, openTimelineRequest(mxmodel.MainPaneID)); got.Err != nil || got.Branch != mxmodel.TimelineLandBottom {
		t.Fatalf("first entry = %+v, want bottom", got)
	}
	if n := len(openTimelineLiveIDs(svc, paginateRoom)); n != cachedRestoreTailLimit || !openTimelineHydrated(svc, paginateRoom) {
		t.Fatalf("after first entry: %d messages, hydrated=%v", n, openTimelineHydrated(svc, paginateRoom))
	}
	evictOpenTimelineRoom(svc, paginateRoom)
	if n := len(openTimelineLiveIDs(svc, paginateRoom)); n != maxInactiveTimelineMsgs || openTimelineHydrated(svc, paginateRoom) {
		t.Fatalf("after eviction: %d messages, hydrated=%v", n, openTimelineHydrated(svc, paginateRoom))
	}

	// $c80 is still in the evicted tail, which must not pass for a hydrated window.
	svc.store.WithLock(func(st *state.Store) {
		st.ReadPositions[paginateRoom] = state.ReadPosition{ScrollAnchorID: "$c80", ScrollAnchorOffset: 4}
	})
	got := svc.OpenTimeline(ctx, openTimelineRequest(mxmodel.MainPaneID))
	if got.Err != nil || got.ResolvedEventID != "$c80" || !got.ExactMatch || got.AnchorOffset != 4 || got.Session != 0 {
		t.Fatalf("landing = %+v, want $c80 at 4 in live", got)
	}
	ids := openTimelineLiveIDs(svc, paginateRoom)
	if len(ids) != cachedRestoreTailLimit || ids[0] != "$c50" || !openTimelineHydrated(svc, paginateRoom) {
		t.Fatalf("live after re-entry = %v, hydrated=%v; want $c50 to $c99", ids, openTimelineHydrated(svc, paginateRoom))
	}
	if n := hs.timelineCalls(); n != 0 {
		t.Fatalf("%d history requests, want none", n)
	}
}

func TestOpenTimelineContiguousSQLiteTargetLandsLive(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	seedOpenTimeline(t, svc, "", openTimelineRange(0, 200)...)
	svc.store.WithLock(func(st *state.Store) {
		st.ReadPositions[paginateRoom] = state.ReadPosition{ScrollAnchorID: "$c60", ScrollAnchorOffset: 7}
	})

	got := svc.OpenTimeline(t.Context(), openTimelineRequest(mxmodel.MainPaneID))
	if got.Err != nil || got.Branch != mxmodel.TimelineLandSavedAnchor || got.ResolvedEventID != "$c60" || !got.ExactMatch || got.AnchorOffset != 7 || got.Session != 0 {
		t.Fatalf("landing = %+v, want $c60 at 7 in live", got)
	}
	// From the tail down to cachedRestoreExtraBefore messages before $c60.
	ids := openTimelineLiveIDs(svc, paginateRoom)
	if len(ids) != 200-60+cachedRestoreExtraBefore || ids[0] != "$c35" || ids[len(ids)-1] != "$c199" {
		t.Fatalf("live = %v, want $c35 to $c199", ids)
	}
	if openTimelineFocused(svc, mxmodel.MainPaneID) != nil || hs.timelineCalls() != 0 {
		t.Fatalf("focused=%v, %d history requests; want live and local only", openTimelineFocused(svc, mxmodel.MainPaneID) != nil, hs.timelineCalls())
	}
}

// With an empty window the room's stale count hides the watermark; once the
// tail is loaded the watermark is too far back for it, so it is paged in.
func TestOpenTimelineStaleUnreadWatermarkPagesIntoLive(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	seedOpenTimeline(t, svc, "", openTimelineRange(0, 200)...)
	svc.store.WithLock(func(st *state.Store) {
		st.ReadPositions[paginateRoom] = state.ReadPosition{EventID: "$c60", Timestamp: openTimelineTime(60)}
	})

	got := svc.OpenTimeline(t.Context(), openTimelineRequest(mxmodel.MainPaneID))
	if got.Err != nil || got.Branch != mxmodel.TimelineLandUnreadDivider || got.ResolvedEventID != "$c60" || got.UnreadDivider.AfterID != "$c60" || got.Session != 0 {
		t.Fatalf("landing = %+v, want unread divider after $c60 in live", got)
	}
	if ids := openTimelineLiveIDs(svc, paginateRoom); len(ids) == 0 || ids[0] != "$c35" || openTimelineFocused(svc, mxmodel.MainPaneID) != nil {
		t.Fatalf("live = %v, focused=%v; want the watermark paged into live", ids, openTimelineFocused(svc, mxmodel.MainPaneID) != nil)
	}
	if n := hs.timelineCalls(); n != 0 {
		t.Fatalf("%d history requests, want none", n)
	}
}

func TestOpenTimelineOlderLocalChunkSplicesOntoLive(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	older := seedOpenTimeline(t, svc, "", openTimelineEvent("$o1", 1), openTimelineEvent("$o2", 2), openTimelineEvent("$o3", 3))
	seedOpenTimeline(t, svc, "gap_live", openTimelineEvent("$n5", 5), openTimelineEvent("$n6", 6))
	// $o3 stayed in RAM from an earlier window, so the older chunk reaches live.
	svc.store.WithLock(func(st *state.Store) {
		o3 := openTimelineLive("$o3")[0]
		o3.TimelinePos = state.TimelinePos{Rank: older[2].Timeline.Rank, Seq: older[2].Timeline.Seq}
		st.Timelines[paginateRoom] = []*state.Message{o3}
	})

	got := svc.OpenTimeline(t.Context(), openTimelineJump("$o1"))
	if got.Err != nil || got.Branch != mxmodel.TimelineLandEvent || got.ResolvedEventID != "$o1" || !got.ExactMatch || got.Session == 0 {
		t.Fatalf("landing = %+v, want $o1 in a focused window", got)
	}
	ft := openTimelineFocused(svc, mxmodel.MainPaneID)
	if ft == nil || ft.Session != got.Session || ft.HistoryEnd != state.HistoryReached {
		t.Fatalf("focused = %+v, want the landed session bridged to live", ft)
	}
	var ids []id.EventID
	for _, m := range ft.Messages {
		ids = append(ids, m.EventID)
	}
	if got, want := strings.Join(eventIDStrings(ids), ","), "$o1,$o2,$o3,$n5,$n6"; got != want {
		t.Fatalf("focused = %s, want %s", got, want)
	}
	if n := hs.timelineCalls(); n != 0 {
		t.Fatalf("%d history requests, want none", n)
	}
}

func TestOpenTimelineFetchesContextWhenTargetIsNotLocal(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{contexts: map[id.EventID]map[string]any{"$remote": {
		"start":         "b1",
		"end":           "f1",
		"events_before": []map[string]any{focusedTestMessage("$r1", 1)},
		"event":         focusedTestMessage("$remote", 2),
		"events_after":  []map[string]any{focusedTestMessage("$r3", 3)},
	}}}
	svc := newOpenTimelineService(t, hs)
	ctx := t.Context()
	seedOpenTimeline(t, svc, "", openTimelineEvent("$n5", 5), openTimelineEvent("$n6", 6))

	svc.store.WithLock(func(st *state.Store) {
		st.ReadPositions[paginateRoom] = state.ReadPosition{EventID: "$remote", ScrollAnchorID: "$n5", ScrollAnchorOffset: 7}
	})
	got := svc.OpenTimeline(ctx, openTimelineJump("$remote"))
	if got.Err != nil || got.ResolvedEventID != "$remote" || !got.ExactMatch || got.Session == 0 {
		t.Fatalf("jump = %+v, want $remote in a focused window", got)
	}
	var ids []id.EventID
	for _, m := range openTimelineFocused(svc, mxmodel.MainPaneID).Messages {
		ids = append(ids, m.EventID)
	}
	if got, want := strings.Join(eventIDStrings(ids), ","), "$r1,$remote,$r3"; got != want {
		t.Fatalf("focused = %s, want %s", got, want)
	}

	svc.FlushReadPositions()
	loaded, err := loadReadPositionsDB(ctx, svc.sqlDB)
	if pos := loaded[paginateRoom]; err != nil || pos.EventID != "$remote" || !pos.Timestamp.Equal(openTimelineTime(2)) || pos.ScrollAnchorID != "$n5" || pos.ScrollAnchorOffset != 7 {
		t.Fatalf("read marker after context load = %+v, err=%v", pos, err)
	}

	anchor := svc.OpenTimeline(ctx, openTimelinePaneAnchor("second", "$remote", 6))
	if anchor.Err != nil || anchor.Branch != mxmodel.TimelineLandSavedAnchor || !anchor.ExactMatch || anchor.AnchorOffset != 6 || anchor.Session == 0 || anchor.Session == got.Session {
		t.Fatalf("pane anchor = %+v, want its own focused session at 6", anchor)
	}
	if ids := eventIDStrings(openTimelineLiveIDs(svc, paginateRoom)); strings.Join(ids, ",") != "$n5,$n6" {
		t.Fatalf("live = %v, context must stay detached", ids)
	}
	if n := hs.count("/context/"); n != 2 {
		t.Fatalf("%d /context requests, want 2", n)
	}
}

func TestOpenTimelineSnapsUnrenderedTargets(t *testing.T) {
	t.Parallel()
	t.Run("hidden in RAM", func(t *testing.T) {
		t.Parallel()
		hs := &openTimelineServer{}
		svc := newOpenTimelineService(t, hs)
		svc.store.WithLock(func(st *state.Store) {
			live := openTimelineLive("$a", "$red", "$b", "$join", "$c", "$ign", "$d")
			live[1].IsRedacted = true
			live[3].StatusKind = state.StatusMemberJoined
			live[5].IsIgnored = true
			st.Rooms[paginateRoom].TimelineHydrated = true
			st.Timelines[paginateRoom] = live
		})
		filter := mxmodel.TimelineFilter{HideIgnored: true, HideJoinLeaves: true, HideDeleted: true}
		for anchor, want := range map[id.EventID]id.EventID{"$red": "$b", "$join": "$c", "$ign": "$d"} {
			req := openTimelinePaneAnchor(mxmodel.MainPaneID, anchor, 9)
			req.Filter = filter
			got := svc.OpenTimeline(t.Context(), req)
			if got.Err != nil || got.ResolvedEventID != want || got.ExactMatch || got.AnchorOffset != 0 || got.Session != 0 {
				t.Errorf("anchor %s = %+v, want nearest %s without offset", anchor, got, want)
			}
		}
		for target, want := range map[id.EventID]error{
			"$red":  mxmodel.ErrHiddenDeletedMessage,
			"$ign":  mxmodel.IgnoredTimelineSender(openTimelineSender),
			"$join": mxmodel.ErrTimelineTargetNotRendered,
		} {
			req := openTimelineJump(target)
			req.Filter = filter
			if got := svc.OpenTimeline(t.Context(), req); !errors.Is(got.Err, want) || got.ResolvedEventID != "" {
				t.Errorf("jump to %s = %+v, want %v without snapping", target, got, want)
			}
		}
		if n := hs.count("/rooms/"); n != 0 {
			t.Fatalf("%d room requests, want none", n)
		}
	})
	t.Run("edit and state event in SQLite", func(t *testing.T) {
		t.Parallel()
		hs := &openTimelineServer{}
		svc := newOpenTimelineService(t, hs)
		edit := openTimelineEvent("$edit", 2)
		edit.RelationType, edit.RelatesTo = event.RelReplace, "$s1"
		edit.Content = jsontext.Value(`{"msgtype":"m.text","body":"* fixed","m.new_content":{"msgtype":"m.text","body":"fixed"},"m.relates_to":{"rel_type":"m.replace","event_id":"$s1"}}`)
		key := ""
		topic := openTimelineEvent("$topic", 4)
		topic.Type, topic.StateKey, topic.RedactedBy, topic.Content = event.StateTopic.Type, &key, "$redaction", jsontext.Value("{}")
		seedOpenTimeline(t, svc, "", openTimelineEvent("$s1", 1), edit, openTimelineEvent("$s2", 3), topic, openTimelineEvent("$s3", 5))

		for anchor, want := range map[id.EventID]id.EventID{"$edit": "$s1", "$topic": "$s3"} {
			got := svc.OpenTimeline(t.Context(), openTimelinePaneAnchor(mxmodel.MainPaneID, anchor, 9))
			if got.Err != nil || got.ResolvedEventID != want || got.ExactMatch || got.AnchorOffset != 0 || got.Session != 0 {
				t.Errorf("anchor %s = %+v, want %s in live without offset", anchor, got, want)
			}
		}
		if n := hs.timelineCalls(); n != 0 {
			t.Fatalf("%d history requests, want none", n)
		}
	})
}

func TestOpenTimelineDeadSavedAnchorFallsBack(t *testing.T) {
	t.Parallel()
	// Every /context request answers M_NOT_FOUND.
	setup := func(t *testing.T, pos state.ReadPosition) (*Service, *openTimelineServer) {
		hs := &openTimelineServer{}
		svc := newOpenTimelineService(t, hs)
		seedOpenTimeline(t, svc, "", openTimelineRange(0, 20)...)
		svc.store.WithLock(func(st *state.Store) { st.ReadPositions[paginateRoom] = pos })
		return svc, hs
	}
	t.Run("to unread divider", func(t *testing.T) {
		t.Parallel()
		svc, hs := setup(t, state.ReadPosition{EventID: "$c5", Timestamp: openTimelineTime(5), ScrollAnchorID: "$gone", ScrollAnchorOffset: 3})
		got := svc.OpenTimeline(t.Context(), openTimelineRequest(mxmodel.MainPaneID))
		if got.Err != nil || got.Branch != mxmodel.TimelineLandUnreadDivider || got.ResolvedEventID != "$c5" || got.AnchorOffset != 0 || got.Session != 0 {
			t.Fatalf("landing = %+v, want the unread divider after $c5", got)
		}
		if n := hs.count("/context/"); n != 1 {
			t.Fatalf("%d /context requests, want 1 for the anchor", n)
		}
	})
	t.Run("to bottom", func(t *testing.T) {
		t.Parallel()
		svc, _ := setup(t, state.ReadPosition{ScrollAnchorID: "$gone", ScrollAnchorOffset: 3})
		got := svc.OpenTimeline(t.Context(), openTimelineRequest(mxmodel.MainPaneID))
		if got.Err != nil || got.Branch != mxmodel.TimelineLandBottom || got.ResolvedEventID != "" || got.Session != 0 {
			t.Fatalf("landing = %+v, want bottom", got)
		}
	})
	t.Run("explicit jump keeps the error", func(t *testing.T) {
		t.Parallel()
		svc, _ := setup(t, state.ReadPosition{})
		if got := svc.OpenTimeline(t.Context(), openTimelineJump("$gone")); !errors.Is(got.Err, mautrix.MNotFound) || got.Branch != mxmodel.TimelineLandEvent {
			t.Fatalf("jump = %+v, want M_NOT_FOUND", got)
		}
	})
	t.Run("unfetchable divider lands at bottom", func(t *testing.T) {
		t.Parallel()
		svc, hs := setup(t, state.ReadPosition{EventID: "$gone"})
		svc.store.WithLock(func(st *state.Store) {
			st.Rooms[paginateRoom].UnreadMainMessages = 30
			st.SetFocusedTimelineLocked(paginateRoom, mxmodel.MainPaneID, &state.FocusedTimeline{TargetEventID: "$old", Messages: openTimelineLive("$old")})
		})
		req := openTimelineRequest(mxmodel.MainPaneID)
		req.Kind = mxmodel.TimelineEntryUnread
		got := svc.OpenTimeline(t.Context(), req)
		if got.Err != nil || got.Branch != mxmodel.TimelineLandBottom || got.ResolvedEventID != "" || got.ExactMatch || got.Session != 0 {
			t.Fatalf("landing = %+v, want bottom", got)
		}
		if openTimelineFocused(svc, mxmodel.MainPaneID) != nil || hs.count("/context/") != 1 {
			t.Fatal("landing at the bottom kept the old focused window")
		}
	})
	t.Run("cancellation is not masked", func(t *testing.T) {
		t.Parallel()
		svc, hs := setup(t, state.ReadPosition{ScrollAnchorID: "$gone"})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		hs.setContextHook(func(id.EventID) { cancel() })
		if got := svc.OpenTimeline(ctx, openTimelineRequest(mxmodel.MainPaneID)); !errors.Is(got.Err, context.Canceled) {
			t.Fatalf("landing = %+v, want context.Canceled", got)
		}
	})
	t.Run("a newer request is not masked", func(t *testing.T) {
		t.Parallel()
		svc, hs := setup(t, state.ReadPosition{ScrollAnchorID: "$gone"})
		newer := make(chan mxmodel.TimelineOpenResult, 1)
		hs.setContextHook(func(id.EventID) { newer <- svc.OpenTimeline(context.Background(), openTimelineJump("$c1")) })
		if got := svc.OpenTimeline(t.Context(), openTimelineRequest(mxmodel.MainPaneID)); !errors.Is(got.Err, context.Canceled) {
			t.Fatalf("superseded landing = %+v, want context.Canceled", got)
		}
		if got := <-newer; got.Err != nil || got.ResolvedEventID != "$c1" {
			t.Fatalf("newer jump = %+v", got)
		}
	})
}

func TestOpenTimelinePaneAnchorsAreIndependent(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	mainPos := state.ReadPosition{EventID: "$d", ScrollAnchorID: "$b", ScrollAnchorOffset: 5}
	svc.store.WithLock(func(st *state.Store) {
		st.Rooms[paginateRoom].TimelineHydrated = true
		st.Timelines[paginateRoom] = openTimelineLive("$a", "$b", "$c", "$d")
		st.ReadPositions[paginateRoom] = mainPos
	})
	ctx := t.Context()
	for name, tc := range map[string]struct {
		req    mxmodel.TimelineOpenRequest
		branch mxmodel.TimelineLandingBranch
		want   id.EventID
		offset float32
	}{
		"main":               {openTimelineRequest(mxmodel.MainPaneID), mxmodel.TimelineLandSavedAnchor, "$b", 5},
		"pane anchor":        {openTimelinePaneAnchor("second", "$c", 3), mxmodel.TimelineLandSavedAnchor, "$c", 3},
		"pane without":       {openTimelineRequest("third"), mxmodel.TimelineLandBottom, "", 0},
		"empty pane anchor":  {openTimelinePaneAnchor("fourth", "", 0), mxmodel.TimelineLandBottom, "", 0},
		"main pane override": {openTimelinePaneAnchor(mxmodel.MainPaneID, "$a", 1), mxmodel.TimelineLandSavedAnchor, "$a", 1},
	} {
		got := svc.OpenTimeline(ctx, tc.req)
		if got.Err != nil || got.Branch != tc.branch || got.ResolvedEventID != tc.want || got.AnchorOffset != tc.offset || got.Session != 0 {
			t.Errorf("%s = %+v, want branch %d at %q offset %v", name, got, tc.branch, tc.want, tc.offset)
		}
	}
	svc.store.WithRLock(func(st *state.Store) {
		if st.ReadPositions[paginateRoom] != mainPos {
			t.Fatalf("opening panes changed the main read position to %+v", st.ReadPositions[paginateRoom])
		}
	})
}

func TestOpenTimelineNormalizesLegacyAnchors(t *testing.T) {
	t.Parallel()
	if got := mxmodel.NormalizeAnchorEventID("status-group:status:$x"); got != "$x" {
		t.Fatalf("NormalizeAnchorEventID = %q, want $x", got)
	}
	svc := newOpenTimelineService(t, &openTimelineServer{})
	svc.store.WithLock(func(st *state.Store) {
		st.Rooms[paginateRoom].TimelineHydrated = true
		st.Timelines[paginateRoom] = openTimelineLive("$a", "$b", "$c")
		st.ReadPositions[paginateRoom] = state.ReadPosition{ScrollAnchorID: "status-group:$b", ScrollAnchorOffset: 4}
	})
	ctx := t.Context()
	if got := svc.OpenTimeline(ctx, openTimelineRequest(mxmodel.MainPaneID)); got.Err != nil || got.ResolvedEventID != "$b" || !got.ExactMatch || got.AnchorOffset != 4 {
		t.Fatalf("status-group anchor = %+v, want $b at 4", got)
	}
	if got := svc.OpenTimeline(ctx, openTimelinePaneAnchor("second", "status:$c", 2)); got.Err != nil || got.ResolvedEventID != "$c" || !got.ExactMatch || got.AnchorOffset != 2 {
		t.Fatalf("status pane anchor = %+v, want $c at 2", got)
	}
	if got := svc.OpenTimeline(ctx, openTimelineJump("status:$a")); got.Err != nil || got.ResolvedEventID != "$a" || !got.ExactMatch {
		t.Fatalf("status jump = %+v, want $a", got)
	}
}

func TestOpenTimelineNewerRequestCancelsOlderGeneration(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	hs := &openTimelineServer{contexts: map[id.EventID]map[string]any{"$slow": {"start": "b", "end": "f", "event": focusedTestMessage("$slow", 1)}}}
	hs.setContextHook(func(eventID id.EventID) {
		if eventID == "$slow" {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
	})
	svc := newOpenTimelineService(t, hs)
	seedOpenTimeline(t, svc, "", openTimelineEvent("$a", 5), openTimelineEvent("$b", 6))

	done := make(chan mxmodel.TimelineOpenResult, 1)
	go func() { done <- svc.OpenTimeline(ctx, openTimelineJump("$slow")) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if got := svc.OpenTimeline(ctx, openTimelineJump("$a")); got.Err != nil || got.ResolvedEventID != "$a" || got.Session != 0 {
		t.Fatalf("newer jump = %+v, want $a in live", got)
	}
	close(release)
	select {
	case got := <-done:
		if !errors.Is(got.Err, context.Canceled) {
			t.Fatalf("older jump = %+v, want context.Canceled", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if ft := openTimelineFocused(svc, mxmodel.MainPaneID); ft != nil {
		t.Fatalf("superseded jump installed %+v", ft)
	}
}

func TestWarmRoomBackgroundLoadsMissingRoomStateAndEvicts(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	var warm []id.RoomID
	svc.store.WithLock(func(st *state.Store) {
		st.Timelines[paginateRoom] = openTimelineLive("$a", "$b")
		st.PinnedMessages[paginateRoom] = []state.PinnedMessage{{EventID: "$pin", Preview: state.MessagePreview{Kind: state.PreviewLoadingPinned}}}
		for i := range maxLoadedRoomsInMemory + 1 {
			rid := id.RoomID(fmt.Sprintf("!warm%d:example.org", i))
			warm = append(warm, rid)
			msgs := make([]*state.Message, 0, 40)
			for j := range 40 {
				msgs = append(msgs, &state.Message{EventID: id.EventID(fmt.Sprintf("$w%d_%d", i, j)), RoomID: rid})
			}
			st.Rooms[rid] = &state.Room{ID: rid, TimelineHydrated: true, HistoryStart: state.HistoryReached}
			st.Timelines[rid] = msgs
		}
	})
	for _, rid := range warm {
		svc.timeline.remember(rid, true)
	}
	svc.SetRoomView(mxmodel.RoomView{PaneID: mxmodel.MainPaneID, RoomID: paginateRoom, Visible: true, Reading: true})

	svc.WarmRoomBackground(t.Context(), paginateRoom)
	svc.store.WithRLock(func(st *state.Store) {
		if len(st.Members[paginateRoom]) == 0 {
			t.Error("member list not fetched")
		}
	})
	if hs.count("/members") == 0 || hs.count("/presence/"+string(openTimelineSender)) == 0 {
		t.Fatalf("requests: members=%d presence=%d", hs.count("/members"), hs.count("/presence/"))
	}
	waitOpenTimeline(t, "the missing pin", func() bool {
		var resolved bool
		svc.store.WithRLock(func(st *state.Store) {
			pins := st.PinnedMessages[paginateRoom]
			resolved = len(pins) == 1 && pins[0].Resolved
		})
		return resolved
	})
	waitOpenTimeline(t, "the oldest inactive room to be evicted", func() bool { return !timelineLoaded(svc, warm[0]) })
	svc.store.WithRLock(func(st *state.Store) {
		if r := st.Rooms[warm[0]]; r.TimelineHydrated || len(st.Timelines[warm[0]]) != maxInactiveTimelineMsgs {
			t.Errorf("evicted room: hydrated=%v, %d messages", r.TimelineHydrated, len(st.Timelines[warm[0]]))
		}
		if !st.Rooms[warm[1]].TimelineHydrated {
			t.Error("eviction went past the cache limit")
		}
	})
	if !timelineLoaded(svc, warm[1]) {
		t.Fatal("eviction unloaded a room within the cache limit")
	}
	if hs.count("/event/$pin") != 1 {
		t.Fatalf("%d pin requests, want 1", hs.count("/event/$pin"))
	}
}

func TestOpenTimelineHydrationLifecycle(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	ctx := t.Context()
	seedOpenTimeline(t, svc, "", openTimelineRange(0, 100)...)
	open := func(step string) {
		t.Helper()
		if got := svc.OpenTimeline(ctx, openTimelineRequest(mxmodel.MainPaneID)); got.Err != nil || got.Branch != mxmodel.TimelineLandBottom {
			t.Fatalf("%s: landing = %+v, want bottom", step, got)
		}
		if !openTimelineHydrated(svc, paginateRoom) || len(openTimelineLiveIDs(svc, paginateRoom)) < cachedRestoreTailLimit {
			t.Fatalf("%s: window not hydrated", step)
		}
	}
	if openTimelineHydrated(svc, paginateRoom) {
		t.Fatal("a new room starts hydrated")
	}
	open("first entry")
	evictOpenTimelineRoom(svc, paginateRoom)
	if openTimelineHydrated(svc, paginateRoom) {
		t.Fatal("eviction kept the room hydrated")
	}
	open("after eviction")
	svc.applySyncComplete(&jsoncmd.SyncComplete{Rooms: map[id.RoomID]*jsoncmd.SyncRoom{paginateRoom: {Reset: true}}})
	if openTimelineHydrated(svc, paginateRoom) || len(openTimelineLiveIDs(svc, paginateRoom)) != 0 {
		t.Fatal("a sync reset kept the room hydrated")
	}
	open("after sync reset")
	if n := hs.timelineCalls(); n != 0 {
		t.Fatalf("%d history requests, want none", n)
	}
}

func TestOpenTimelineEmptyMarkedUnreadRoomClearsOnLanding(t *testing.T) {
	t.Parallel()
	hs := &openTimelineServer{}
	svc := newOpenTimelineService(t, hs)
	ctx := t.Context()
	if err := svc.client.DB.Room.CreateRow(ctx, openTimelineEmptyRoom); err != nil {
		t.Fatal(err)
	}
	svc.store.WithLock(func(st *state.Store) {
		st.Rooms[openTimelineEmptyRoom] = &state.Room{ID: openTimelineEmptyRoom, MarkedUnread: true, UnreadMessages: 3}
		st.SetThreadUnreadLocked(openTimelineEmptyRoom, map[id.EventID]state.UnreadCounts{"$root": {Messages: 3}}, map[id.EventID]bool{"$root": true})
	})

	req := openTimelineRequest(mxmodel.MainPaneID)
	req.RoomID = openTimelineEmptyRoom
	got := svc.OpenTimeline(ctx, req)
	if got.Err != nil || got.Branch != mxmodel.TimelineLandBottom || !got.MarkReadOnLand || got.MarkReadEventID != "" {
		t.Fatalf("landing = %+v, want bottom that marks read without an event", got)
	}
	if !openTimelineHydrated(svc, openTimelineEmptyRoom) {
		t.Fatal("empty room not hydrated after its history ended")
	}
	if svc.AdvanceReadPosition(ctx, openTimelineEmptyRoom, mxmodel.MainPaneID, nil, false) {
		t.Fatal("a read position away from the bottom cleared unread state")
	}
	if !svc.AdvanceReadPosition(ctx, openTimelineEmptyRoom, mxmodel.MainPaneID, nil, true) {
		t.Fatal("landing at the bottom did not clear the empty room")
	}
	svc.store.WithRLock(func(st *state.Store) {
		if r := st.Rooms[openTimelineEmptyRoom]; r.MarkedUnread || r.UnreadMainMessages != 0 || r.UnreadMessages != 3 {
			t.Fatalf("room after landing = %+v, want only the thread's 3 unread", r)
		}
	})
	if svc.AdvanceReadPosition(ctx, openTimelineEmptyRoom, mxmodel.MainPaneID, nil, true) {
		t.Fatal("clearing an already read room reported a change")
	}
	if n := hs.count("/receipt/"); n != 0 {
		t.Fatalf("%d receipts sent for a room without events", n)
	}
}

func TestAdvanceReadPositionWithoutMessageNeedsEmptyWindow(t *testing.T) {
	t.Parallel()
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Rooms[paginateRoom] = &state.Room{ID: paginateRoom, MarkedUnread: true, UnreadMainMessages: 2, UnreadMessages: 2}
		s.Timelines[paginateRoom] = openTimelineLive("$a")
	})
	svc := &Service{store: st}
	if svc.AdvanceReadPosition(t.Context(), paginateRoom, mxmodel.MainPaneID, nil, true) {
		t.Fatal("a nil message cleared a window that has messages")
	}
	st.WithRLock(func(s *state.Store) {
		if r := s.Rooms[paginateRoom]; !r.MarkedUnread || r.UnreadMainMessages != 2 {
			t.Fatalf("room = %+v, want unread state kept", r)
		}
	})
}
