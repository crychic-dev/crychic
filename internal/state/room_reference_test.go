// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import "testing"

func TestRoomReference(t *testing.T) {
	s := NewStore()
	s.Account = AccountState{LoggedIn: true, UserID: "@user:test"}
	const alias = "#Case:test"
	room := Room{ID: "!r", CanonicalAlias: alias, Name: "Bloom"}
	s.Rooms[room.ID] = &room
	s.Rooms["!s"] = &Room{ID: "!s", Name: room.Name, IsSpace: true, CanonicalAlias: "#s:test"}
	aliases := s.RoomAliases()
	ref := s.BindRoomReference(alias, aliases)
	if ref.ID != room.ID || ref != s.BindRoomReference("!r", nil) || ref != s.BindRoomReference(alias, nil) || !ref.Matches(s.BindTimeline(TimelineTarget{Room: room.ID})) {
		t.Fatal("identity", ref)
	}
	space := s.BindRoomReference("#s:test", aliases)
	if !space.Space || space.ID != "!s" || s.BindTimeline(TimelineTarget{Room: space.ID}) != nil {
		t.Fatal("space", space)
	}
	for _, invalid := range []string{"Bloom", "#case:test", "!R", "", "#unknown:test"} {
		if s.BindRoomReference(invalid, nil).ID != "" {
			t.Fatal(invalid)
		}
	}
	s.Rooms["!other"] = &Room{ID: "!other", CanonicalAlias: alias}
	if s.BindRoomReference(alias, nil).ID != "" || s.BindRoomReference(alias, s.RoomAliases()).ID != "" {
		t.Fatal("ambiguous alias")
	}
	delete(s.Rooms, "!other")
	replacement := room
	s.Rooms[room.ID] = &replacement
	if s.BindRoomReference(alias, nil) != ref {
		t.Fatal("metadata replacement revoked membership")
	}
	s.DropTimelinesLocked(room.ID)
	if s.BindRoomReference(alias, nil) == ref || ref.Matches(s.BindTimeline(TimelineTarget{Room: room.ID})) {
		t.Fatal("stale rejoin")
	}
	replacement.CanonicalAlias = "#other:test"
	if s.BindRoomReference(alias, aliases).ID != "" {
		t.Fatal("detached mapping outlived alias")
	}
}
