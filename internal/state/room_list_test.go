// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"slices"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"
)

func requireListIDs(t *testing.T, rooms []*Room, want ...id.RoomID) {
	t.Helper()
	got := make([]id.RoomID, 0, len(rooms))
	for _, r := range rooms {
		got = append(got, r.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
}

func TestSearchRoomsUsesOnlyReadableRecentMessages(t *testing.T) {
	s := NewStore()
	s.Rooms["!room"] = &Room{ID: "!room"}
	s.Timelines["!left"] = []*Message{{EventID: "$gone", Body: "gone"}}
	s.Timelines["!room"] = []*Message{
		{EventID: "$old", Body: "old"},
		{EventID: "$first", Body: "first"},
		{EventID: "$removed", Body: "removed", IsRedacted: true},
		{EventID: "$encrypted", Body: "hidden", DecryptionError: "unavailable"},
		{EventID: "$local", Body: "pending", IsPending: true},
	}
	for range 45 {
		s.Timelines["!room"] = append(s.Timelines["!room"], nil)
	}
	latest := &Message{EventID: "$new", Body: "new"}
	s.Timelines["!room"] = append(s.Timelines["!room"], latest)
	hits := s.SearchRooms().Recent
	latest.Body = "changed"
	if len(hits) != 1 || !slices.Equal(hits["!room"], []RecentMessage{{Event: "$new", Body: "new"}, {Event: "$first", Body: "first"}}) {
		t.Fatal(hits)
	}
}

func TestDirectChildrenAndSharedRoomIdentity(t *testing.T) {
	s := NewStore()
	for _, name := range []string{"A", "B", "C", "D", "R", "S", "T"} {
		key := id.RoomID("!" + name)
		s.Rooms[key] = &Room{ID: key, Name: name, IsSpace: name < "R"}
	}
	s.SpaceEdges["!A"] = []id.RoomID{"!C", "!R", "!C", "!D", "!R", "!A"}
	s.SpaceEdges["!B"] = []id.RoomID{"!R"}
	s.SpaceEdges["!C"] = []id.RoomID{"!A", "!S"}
	s.Rooms["!R"].DMUserID = "@dm:e"
	s.Rooms["!R"].IsLowPriority = true
	s.Rooms["!R"].UnreadMessages = 3
	s.Rooms["!S"].IsFavourite = true
	s.Rooms["!T"].IsServerNotice = true
	s.Rooms["!T"].DMUserID = "@notice:e"
	s.Invites["!inv"] = Invite{RoomID: "!inv", IsDirect: true}
	s.HomeHidesSpaceRooms = true
	s.RebuildSpaces()
	list := func(kind ScopeKind, parent id.RoomID) RoomList {
		return s.RoomList(RoomScope{Kind: kind, SpaceID: parent}, RoomFilter{}, RoomOrderActivity)
	}
	all := list(ScopeAll, "")
	requireListIDs(t, all.Rooms, "!R", "!S", "!T")
	var unread int
	for _, r := range all.Rooms {
		unread += r.UnreadMessages
	}
	if unread != 3 {
		t.Fatalf("aggregate unread = %d", unread)
	}
	requireListIDs(t, list(ScopeHome, "").Rooms, "!T")
	requireListIDs(t, list(ScopeDirect, "").Rooms, "!R")
	a := list(ScopeSpace, "!A")
	requireListIDs(t, a.Rooms, "!R")
	requireListIDs(t, a.Spaces, "!C", "!D")
	requireListIDs(t, list(ScopeSpace, "!C").Rooms, "!S")
	requireListIDs(t, list(ScopeSpace, "!B").Rooms, "!R")
	requireListIDs(t, list(ScopeSpace, "!D").Rooms)
	requireListIDs(t, list(ScopeSpace, "!R").Rooms)
	requireListIDs(t, list(ScopeAll, "!A").Rooms)
	requireListIDs(t, list(ScopeSpace, "").Rooms)
	if got := s.InvitesForSpace(SpaceIDDMs, RoomKindAll); len(got) != 1 || got[0].RoomID != "!inv" {
		t.Fatal("invitation lost or treated as joined")
	}
	s.SpaceEdges["!A"] = []id.RoomID{"!C", "!D"}
	s.Rooms["!R"].UnreadMessages = 0
	requireListIDs(t, list(ScopeSpace, "!A").Rooms)
	for _, rows := range [][]*Room{list(ScopeSpace, "!B").Rooms, list(ScopeDirect, "").Rooms, list(ScopeAll, "").Rooms} {
		if rows[0].ID != "!R" || rows[0].IsUnread() {
			t.Fatal("membership or unread leaked between paths")
		}
	}
	if !a.Rooms[0].IsUnread() {
		t.Fatal("old snapshot mutated by a later read")
	}
}

func TestSpaceIndicatorsShareTheAggregateScope(t *testing.T) {
	s := NewStore()
	for _, key := range []id.RoomID{"!A", "!B", "!C"} {
		s.Rooms[key] = &Room{ID: key, IsSpace: true}
	}
	s.Rooms["!R"] = &Room{ID: "!R", DMUserID: "@dm:test", UnreadNotifs: 1, UnreadHighlights: 1}
	s.SpaceEdges["!A"] = []id.RoomID{"!C"}
	s.SpaceEdges["!C"] = []id.RoomID{"!R"}
	s.SpaceEdges["!B"] = []id.RoomID{"!R"}
	s.Invites["!i"] = Invite{RoomID: "!i", IsDirect: true}
	s.SetHomeHidesSpaceRooms(true)
	if len(s.Spaces) != 4 {
		t.Fatalf("scopes %+v", s.Spaces)
	}
	for _, sp := range s.Spaces {
		if !sp.HasUnread || sp.HasMention != (sp.Kind != SpaceHome) {
			t.Errorf("hidden room or invitation leaked into mentions: %+v", sp)
		}
	}
	s.SetHomeHidesSpaceRooms(false)
	for _, sp := range s.Spaces {
		if !sp.HasMention {
			t.Errorf("missing shared highlight on %+v", sp)
		}
	}
	s.Rooms["!R"].UnreadNotifs, s.Rooms["!R"].UnreadHighlights = 0, 0
	s.RebuildSpaces()
	for _, sp := range s.Spaces {
		if sp.HasMention || sp.HasUnread != (sp.Kind != SpaceMatrix) {
			t.Errorf("wrong state after read: %+v", sp)
		}
	}
}

func TestRoomListOrderingFilteringAndIsolation(t *testing.T) {
	s := NewStore()
	s.Rooms["!c"] = &Room{ID: "!c", Name: "Garden", MarkedUnread: true, DMUserID: "@d:e", UnreadHighlights: 1}
	s.Rooms["!b"] = &Room{ID: "!b", Name: "garden", NotifyLevel: RoomNotifyMute}
	s.Rooms["!a"] = &Room{ID: "!a", Name: "Zoo", SortingTimestamp: time.Unix(21, 0)}
	s.Rooms["!a"].Preview = MessagePreview{Kind: PreviewStatus, Status: &Message{Body: "joined", Reactions: []Reaction{{Key: "star"}}}}
	s.Typing["!a"] = []string{"Alice"}
	scope := RoomScope{Kind: ScopeAll}
	l := s.RoomList(scope, RoomFilter{}, RoomOrderActivity)
	requireListIDs(t, l.Rooms, "!a", "!b", "!c")
	l.Typing["!a"][0] = "Bob"
	l.Rooms[0].Preview.Status.Body = "changed"
	l.Rooms[0].Preview.Status.Reactions[0].Key = "changed"
	if s.Typing["!a"][0] != "Alice" || s.Rooms["!a"].Preview.Status.Body != "joined" || s.Rooms["!a"].Preview.Status.Reactions[0].Key != "star" {
		t.Fatal("mutable room-list data escaped the lock")
	}
	requireListIDs(t, s.RoomList(scope, RoomFilter{}, RoomOrderUnreadFirst).Rooms, "!c", "!a", "!b")
	requireListIDs(t, s.RoomList(scope, RoomFilter{}, RoomOrderName).Rooms, "!b", "!c", "!a")
	requireListIDs(t, s.RoomList(scope, RoomFilter{Kind: RoomKindGroup, HideMuted: true}, RoomOrderActivity).Rooms, "!a")
	requireListIDs(t, s.RoomList(scope, RoomFilter{UnreadOnly: true, MentionsOnly: true}, RoomOrderActivity).Rooms, "!c")
	requireListIDs(t, s.RoomList(RoomScope{Kind: ScopeDirect}, RoomFilter{Kind: RoomKindGroup}, RoomOrderActivity).Rooms, "!c")
}
