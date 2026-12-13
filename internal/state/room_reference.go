// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import "maunium.net/go/mautrix/id"

// RoomReference identifies one joined destination as shown, not a directory
// assertion. The zero value means the target needs separate inspection.
type RoomReference struct {
	ID         id.RoomID
	Name       string
	Alias      id.RoomAlias
	Space      bool
	membership *timelineToken
}

// RoomAliases is a detached display index. Empty IDs mark ambiguous names.
type RoomAliases map[id.RoomAlias]id.RoomID

func (s *Store) RoomAliases() RoomAliases {
	s.mu.RLock()
	defer s.mu.RUnlock()
	index := make(RoomAliases)
	for key, r := range s.Rooms {
		if r == nil || key != r.ID || r.CanonicalAlias == "" {
			continue
		}
		if _, seen := index[r.CanonicalAlias]; seen {
			key = ""
		}
		index[r.CanonicalAlias] = key
	}
	return index
}

// BindRoomReference uses the display index only when supplied. Commands
// pass nil to check the live mapping even before the next store revision.
func (s *Store) BindRoomReference(target string, aliases RoomAliases) RoomReference {
	if len(target) < 2 || target[0] != '!' && target[0] != '#' {
		return RoomReference{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Account.LoggedIn || s.Account.UserID == "" {
		return RoomReference{}
	}
	key := id.RoomID(target)
	if target[0] == '#' {
		alias := id.RoomAlias(target)
		key = aliases[alias]
		if aliases == nil {
			for rid, r := range s.Rooms {
				if r != nil && rid == r.ID && r.CanonicalAlias == alias {
					if key != "" {
						return RoomReference{}
					}
					key = rid
				}
			}
		}
	}
	r := s.Rooms[key]
	if r == nil || key == "" || r.ID != key || target[0] == '#' && string(r.CanonicalAlias) != target {
		return RoomReference{}
	}
	return RoomReference{ID: key, Name: r.Name, Alias: r.CanonicalAlias, Space: r.IsSpace, membership: s.membershipLocked(key)}
}

func (ref RoomReference) Matches(view *TimelineView) bool {
	return view != nil && ref.ID == view.target.Room && !ref.Space && ref.membership != nil && ref.membership == view.token
}
