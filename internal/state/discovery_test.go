// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"context"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"
)

func TestDiscoveryOwnershipAndVisibility(t *testing.T) {
	s := NewStore()
	s.Account = AccountState{LoggedIn: true, UserID: "@alice:e", DeviceID: "one"}
	s.Rooms["!s"] = &Room{ID: "!s", IsSpace: true}
	s.SpaceEdges["!s"] = []id.RoomID{"!public", "!invite", "!joined"}
	s.Invites["!invite"] = Invite{RoomID: "!invite"}
	s.Rooms["!joined"] = &Room{ID: "!joined"}
	now := time.Unix(20, 0)
	scope := RoomScope{Kind: ScopeSpace, SpaceID: "!s"}
	query := func() RoomList { return s.RoomList(scope, RoomFilter{}, RoomOrderActivity) }
	begin := func(retry bool) (*Discovery, context.Context) {
		ctx, cancel := context.WithCancel(t.Context())
		task := s.StartDiscoveryLocked("!s", retry, now, cancel)
		if task == nil {
			cancel()
		}
		return task, ctx
	}
	if query().Discovery != DiscoveryIdle {
		t.Fatal("discovery must be lazy")
	}
	first, ctx := begin(false)
	if next, _ := begin(true); next != nil || first == nil || query().Discovery != DiscoveryLoading {
		t.Fatal("duplicate discovery")
	}
	if !s.FinishDiscoveryLocked(first, DiscoveryDenied, []SpaceChildRoom{{ID: "!public"}}, now) || ctx.Err() == nil {
		t.Fatal("denied request not finalized")
	}
	if next, _ := begin(false); next != nil || query().Discovery != DiscoveryDenied || len(query().Unjoined) != 0 {
		t.Fatal("denied result leaked or retried automatically")
	}
	second, _ := begin(true)
	if !s.FinishDiscoveryLocked(second, DiscoveryFailed, nil, now) || query().Discovery != DiscoveryFailed {
		t.Fatal("failed request shown as empty")
	}
	third, _ := begin(true)
	if !s.FinishDiscoveryLocked(third, DiscoveryLoaded, nil, now) || query().Discovery != DiscoveryLoaded || len(query().Unjoined) != 0 {
		t.Fatal("empty success not published")
	}
	now = now.Add(119 * time.Second)
	if next, _ := begin(false); next != nil {
		t.Fatal("invalidated before expiry")
	}
	now = now.Add(time.Second)
	fourth, _ := begin(false)
	entries := []SpaceChildRoom{{ID: "!public", Via: []string{"e"}}, {ID: "!invite"}, {ID: "!joined"}, {ID: "!revoked"}}
	if !s.FinishDiscoveryLocked(fourth, DiscoveryLoaded, entries, now) {
		t.Fatal("expired request did not refresh")
	}
	list := query()
	if len(list.Unjoined) != 1 || list.Unjoined[0].ID != "!public" {
		t.Fatalf("wrong unjoined rows: %+v", list.Unjoined)
	}
	list.Unjoined[0].Via[0] = "modified"
	ch, ok := s.FindSpaceChildRoom("!public")
	if !ok || ch.Via[0] != "e" {
		t.Fatal("via escaped store")
	}
	ch.Via[0] = "mutated"
	if query().Unjoined[0].Via[0] != "e" {
		t.Fatal("lookup leaked cache")
	}
	if _, ok := s.FindSpaceChildRoom("!revoked"); ok {
		t.Fatal("stale hierarchy revived a removed link")
	}
	if len(s.RoomList(scope, RoomFilter{UnreadOnly: true}, RoomOrderActivity).Unjoined) != 0 {
		t.Fatal("activity view contains unjoined room")
	}
	s.Rooms["!public"] = &Room{ID: "!public"}
	if len(query().Unjoined) != 0 || len(query().Rooms) != 2 {
		t.Fatal("membership transition duplicated room")
	}
}

func TestChildLeaveRevokesParentSummaries(t *testing.T) {
	s := NewStore()
	s.Account = AccountState{LoggedIn: true, UserID: "@alice:e"}
	for _, parent := range []id.RoomID{"!first", "!second", "!other"} {
		s.Rooms[parent] = &Room{ID: parent, IsSpace: true}
		s.SpaceEdges[parent] = []id.RoomID{"!child"}
	}
	s.SpaceEdges["!other"] = []id.RoomID{"!different"}
	now := time.Now()
	for _, parent := range []id.RoomID{"!first", "!other"} {
		_, cancel := context.WithCancel(t.Context())
		task := s.StartDiscoveryLocked(parent, false, now, cancel)
		s.FinishDiscoveryLocked(task, DiscoveryLoaded, []SpaceChildRoom{{ID: s.SpaceEdges[parent][0]}}, now)
	}
	ctx, cancel := context.WithCancel(t.Context())
	pending := s.StartDiscoveryLocked("!second", false, now, cancel)
	s.RevokeDiscoveryLocked([]id.RoomID{"!child"})
	if ctx.Err() == nil || s.FinishDiscoveryLocked(pending, DiscoveryLoaded, []SpaceChildRoom{{ID: "!child"}}, now) {
		t.Fatal("pending parent lookup survived a child departure")
	}
	if _, ok := s.FindSpaceChildRoom("!child"); ok {
		t.Fatal("previously allowed summary stayed visible")
	}
	if _, ok := s.FindSpaceChildRoom("!different"); !ok {
		t.Fatal("unrelated parent data lost")
	}
}

func TestDiscoveryRevocationPrecedesLateDelivery(t *testing.T) {
	for _, cause := range []string{"leave", "device", "owner", "clear", "edge"} {
		t.Run(cause, func(t *testing.T) {
			s := NewStore()
			s.Account = AccountState{UserID: "@a:e", LoggedIn: true}
			s.Rooms["!s"] = &Room{ID: "!s", IsSpace: true}
			ctx, cancel := context.WithCancel(t.Context())
			now := time.Now()
			old := s.StartDiscoveryLocked("!s", false, now, cancel)
			switch cause {
			case "leave":
				delete(s.Rooms, "!s")
			case "device":
				s.Account.DeviceID = "two"
			case "owner":
				s.Account.UserID = "@b:e"
			case "clear":
				s.Clear()
			case "edge":
				s.DropDiscoveryLocked("!s")
			}
			if s.FinishDiscoveryLocked(old, DiscoveryLoaded, []SpaceChildRoom{{ID: "!private"}}, now) || ctx.Err() == nil || len(s.SpaceHierarchy) != 0 {
				t.Fatal("late response crossed a revocation")
			}
		})
	}
}
