// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"slices"
	"testing"
	"time"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestOnlyCurrentForwardLinksEnterSpace(t *testing.T) {
	st := state.NewStore()
	st.Account = state.AccountState{LoggedIn: true, UserID: "@me:e"}
	st.Rooms["!a"] = &state.Room{ID: "!a", IsSpace: true}
	st.Rooms["!r"] = &state.Room{ID: "!r"}
	st.SpaceEdges["!b"] = []id.RoomID{"!r"}
	applySpaceLinksLocked(st, &jsoncmd.SyncComplete{
		SpaceEdges: map[id.RoomID][]*database.SpaceEdge{
			"!a": {nil, {ChildID: "!parentOnly", ParentEventRowID: 1, ParentValidated: true, Canonical: true},
				{ChildID: "!r", ChildEventRowID: 3}, {ChildID: "!r", ChildEventRowID: 3},
				{ChildID: "!a", ChildEventRowID: 4}, {ChildEventRowID: 5}, {ChildID: "not-a-room", ChildEventRowID: 6}},
		},
	})
	if !slices.Equal(st.SpaceEdges["!a"], []id.RoomID{"!r"}) {
		t.Fatalf("unpublished edge in %v", st.SpaceEdges)
	}
	key := "!r"
	update := &jsoncmd.SyncComplete{Rooms: map[id.RoomID]*jsoncmd.SyncRoom{
		"!a": {State: map[event.Type]map[string]database.EventRowID{event.StateSpaceChild: {key: 7}}, Events: []*database.Event{
			{Type: event.StateSpaceChild.Type, RowID: 5, StateKey: &key, Content: []byte("{}")},
			{Type: event.StateSpaceChild.Type, RowID: 7, StateKey: &key, Content: []byte(`{"via":["e"]}`)},
		}},
	}}
	applySpaceLinksLocked(st, update)
	if !slices.Equal(st.SpaceEdges["!a"], []id.RoomID{"!r"}) {
		t.Fatal("old revocation won over current event")
	}
	ctx, cancel := context.WithCancel(t.Context())
	task := st.StartDiscoveryLocked("!a", false, time.Now(), cancel)
	update.Rooms["!a"].Events[1].Content = []byte(`{"via":[]}`)
	applySpaceLinksLocked(st, update)
	if ctx.Err() == nil || st.FinishDiscoveryLocked(task, state.DiscoveryLoaded, []state.SpaceChildRoom{{ID: "!r"}}, time.Now()) {
		t.Fatal("edge removal did not revoke outstanding metadata request")
	}
	if edges, ok := st.SpaceEdges["!a"]; !ok || len(edges) != 0 || len(st.SpaceEdges["!b"]) != 1 || st.Rooms["!r"] == nil {
		t.Fatal("last-link removal either lost membership or kept a stale path")
	}
}

func TestRoomDetailsReverseClaimsAndVisibility(t *testing.T) {
	st := state.NewStore()
	s := NewLocalService(st)
	s.powerLevels = make(map[id.RoomID]*event.PowerLevelsEventContent)
	for _, rid := range []id.RoomID{"!a", "!b", "!c", "!d"} {
		st.Rooms[rid] = &state.Room{ID: rid, IsSpace: true, Name: string(rid)}
	}
	st.Rooms["!r"] = &state.Room{ID: "!r"}
	st.SpaceEdges["!a"] = []id.RoomID{"!r", "!d", "!private", "!invited", "!summary"}
	st.Invites["!invited"] = state.Invite{RoomID: "!invited", IsSpace: true}
	st.SpaceHierarchy["!a"] = []state.SpaceChildRoom{{ID: "!summary"}, {ID: "!r"}}
	s.powerLevels["!b"] = &event.PowerLevelsEventContent{Users: map[id.UserID]int{"@owner:e": 75}, Events: map[string]int{event.StateSpaceChild.Type: 75}}
	s.powerLevels["!c"] = &event.PowerLevelsEventContent{Users: map[id.UserID]int{"@owner:e": 74}, Events: map[string]int{event.StateSpaceChild.Type: 75}}
	d := &RoomDetails{ID: "!r"}
	s.addSpaceRelations(t.Context(), d, []parentClaim{{"!a", "@other:e"}, {"!b", "@owner:e"}, {"!c", "@owner:e"}, {"!d", "@owner:e"}, {"!hidden", "@owner:e"}})
	if !slices.Equal(d.ParentSpaceIDs, []id.RoomID{"!a", "!b"}) || !slices.Equal(d.ParentSpaces, []string{"!a", "!b"}) {
		t.Fatalf("wrong reverse links/authorization %v %v", d.ParentSpaceIDs, d.ParentSpaces)
	}
	if len(st.SpaceEdges["!b"]) != 0 {
		t.Fatal("reverse claim became a published link")
	}
	parent := s.GetRoomDetails(t.Context(), "!a")
	if parent.ChildRooms != 2 || parent.ChildSpaces != 2 {
		t.Fatalf("hidden target leaked or type mismatch: %d rooms, %d spaces", parent.ChildRooms, parent.ChildSpaces)
	}
}
