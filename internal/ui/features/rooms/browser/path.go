// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"slices"

	"pingwink/internal/state"
)

// Valid checks the current chain, not the snapshot that rendered the row.
// A tab switch retains history but adds no Matrix child edge.
func (v *Visit) Valid(store *state.Store) bool {
	if v == nil {
		return false
	}
	valid := true
	store.WithRLock(func(s *state.Store) {
		for ; v != nil && v.Scope.Kind == state.ScopeSpace; v = v.Parent {
			id := v.Scope.SpaceID
			room := s.Rooms[id]
			if room == nil || !room.IsSpace {
				valid = false
				return
			}
			if !v.Child {
				return
			}
			if v.Parent == nil || v.Parent.Scope.Kind != state.ScopeSpace || !slices.Contains(s.SpaceEdges[v.Parent.Scope.SpaceID], id) {
				valid = false
				return
			}
		}
	})
	return valid
}
