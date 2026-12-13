// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"testing"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestRootHistoryIsNotAnEdge(t *testing.T) {
	s := state.NewStore()
	space := func(key id.RoomID, parent *Visit, child bool) *Visit {
		s.Rooms[key] = &state.Room{ID: key, IsSpace: true}
		return &Visit{Scope: state.RoomScope{Kind: state.ScopeSpace, SpaceID: key}, Parent: parent, Child: child}
	}
	root := space("!a:test", nil, false)
	other := space("!b:test", root, false)
	next := space("!c:test", other, true)
	s.SpaceEdges["!b:test"] = []id.RoomID{"!c:test"}
	delete(s.Rooms, "!a:test")
	if !next.Valid(s) {
		t.Fatal("unrelated history invalidated the visit")
	}
	delete(s.SpaceEdges, "!b:test")
	if next.Valid(s) {
		t.Fatal("missing direct edge admitted")
	}
}
