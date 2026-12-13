// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rooms

import (
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestCurrentTargets(t *testing.T) {
	const parent, child id.RoomID = "!p:test", "!r:test"
	s := state.NewStore()
	s.WithLock(func(s *state.Store) {
		s.Rooms[parent] = &state.Room{ID: parent, IsSpace: true}
		s.SpaceHierarchy[parent] = []state.SpaceChildRoom{{ID: child, Via: []string{"test"}}}
	})
	if !(Command{Room: parent, Verb: Inspect}).Allowed(s, true) || (Command{Room: parent, Verb: SetFavorite}).Allowed(s, true) {
		t.Fatal("wrong space verbs")
	}
	got, ok := Summary(s, parent, child, "", false)
	if !ok {
		t.Fatal("missing route")
	}
	got.Via[0] = "changed"
	got, ok = Summary(s, parent, child, "", false)
	if !ok || got.Via[0] != "test" {
		t.Fatal("shared route")
	}
	s.WithLock(func(s *state.Store) { s.SpaceEdges[parent] = nil })
	if _, ok = Summary(s, parent, child, "", false); ok {
		t.Fatal("removed edge")
	}
	stamp := time.Unix(123, 0)
	s.WithLock(func(s *state.Store) {
		s.SpaceEdges[parent] = []id.RoomID{child}
		s.Invites[child] = state.Invite{RoomID: child, Inviter: "@a:test", ReceivedAt: stamp}
	})
	if _, ok = Summary(s, parent, child, "", false); ok {
		t.Fatal("invited child still discoverable")
	}
	if _, ok = Invitation(s, child, "@a:test", stamp, false, AcceptInvitation); !ok {
		t.Fatal("missing invitation")
	}
	if _, ok = Invitation(s, child, "@a:test", stamp.Add(-time.Minute), false, DeclineInvitation); ok {
		t.Fatal("older invitation")
	}
	s.WithLock(func(s *state.Store) { s.Rooms[child] = &state.Room{ID: child, IsServerNotice: true} })
	if _, ok = Invitation(s, child, "@a:test", stamp, false, AcceptInvitation); ok {
		t.Fatal("already joined")
	}
	if (Command{Room: child, Verb: Leave}).Allowed(s, false) {
		t.Fatal("left server notice")
	}
}
