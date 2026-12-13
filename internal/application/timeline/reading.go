// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import "pingwink/internal/state"

// Reading authorizes the scope, not the transport. Detached jumps cannot skip
// unread history. Only a window continuing the visit boundary can advance it.
func (r *Reader) Reading(s *state.TimelineSnapshot, p state.Reading) (state.Reading, bool) {
	if s == nil || r.Snapshot() != s || r.pending != nil || !r.view.Matches(s) {
		return state.Reading{}, false
	}
	switch {
	case s.Stream.Thread != "":
		p.Anchor, p.Offset = "", 0
	case s.Stream.Focus != "":
		if _, ok := s.Index.Find(s.Position.EventID); !ok && r.UnreadAt() < 0 {
			return state.Reading{}, false
		}
		p.Anchor, p.Offset, p.End = "", 0, false
	}
	return p, p.Valid(s)
}
