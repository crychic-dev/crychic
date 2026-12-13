// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"slices"

	"maunium.net/go/mautrix/id"
)

type ScopeKind uint8

const (
	ScopeHome ScopeKind = iota
	ScopeAll
	ScopeDirect
	ScopeSpace
)

// RoomScope carries a room ID only for an actual Matrix space.
type RoomScope struct {
	Kind    ScopeKind
	SpaceID id.RoomID
}

type RoomList struct {
	Rooms     []*Room
	Spaces    []*Room
	Typing    map[id.RoomID][]string
	Recent    map[id.RoomID][]RecentMessage
	Discovery DiscoveryPhase
	Unjoined  []SpaceChildRoom
}

// RecentMessage holds only the searchable part of a live, readable event.
type RecentMessage struct {
	Event      id.EventID
	Sender     id.UserID
	Name, Body string
}

// SearchRooms snapshots the same joined rooms as All, plus the recent end
// of each loaded timeline. Do not copy history on ordinary sidebar refreshes.
func (s *Store) SearchRooms() RoomList {
	s.mu.RLock()
	list := s.roomListLocked(RoomScope{Kind: ScopeAll}, RoomFilter{})
	list.Recent = make(map[id.RoomID][]RecentMessage)
	for room, messages := range s.Timelines {
		if r := s.Rooms[room]; r == nil || r.IsSpace || len(messages) == 0 {
			continue
		}
		const window = 50
		var recent []RecentMessage
		for i := len(messages) - 1; i >= max(0, len(messages)-window); i-- {
			m := messages[i]
			if m == nil || m.IsRedacted || m.IsPending || m.IsStatus || m.DecryptionError != "" || len(m.EventID) < 2 || m.EventID[0] != '$' {
				continue
			}
			recent = append(recent, RecentMessage{m.EventID, m.Sender, m.SenderName, m.Body})
		}
		list.Recent[room] = recent
	}
	s.mu.RUnlock()
	slices.SortFunc(list.Rooms, RoomOrderActivity.compare)
	return list
}

// RoomList takes one detached snapshot, independent of the sidebar's visual grouping.
func (s *Store) RoomList(scope RoomScope, filter RoomFilter, order RoomOrder) RoomList {
	s.mu.RLock()
	list := s.roomListLocked(scope, filter)
	s.mu.RUnlock()
	slices.SortFunc(list.Rooms, order.compare)
	sortSpacesByName(list.Spaces)
	return list
}

func (s *Store) roomListLocked(scope RoomScope, filter RoomFilter) RoomList {
	var list RoomList
	parent := scope.SpaceID
	if scope.Kind > ScopeSpace || (scope.Kind == ScopeSpace) != (parent != "") {
		return list
	}
	if scope.Kind == ScopeSpace && !s.joinedSpaceLocked(parent) {
		return list
	}

	addRoom := func(r *Room) {
		if !filter.keeps(r, scope.Kind == ScopeHome || scope.Kind == ScopeAll) {
			return
		}
		cp := *r
		if r.Preview.Status != nil {
			cp.Preview.Status = detachedCopy(r.Preview.Status)
		}
		list.Rooms = append(list.Rooms, &cp)
		if names := s.Typing[r.ID]; len(names) > 0 {
			if list.Typing == nil {
				list.Typing = make(map[id.RoomID][]string)
			}
			list.Typing[r.ID] = slices.Clone(names)
		}
	}
	if scope.Kind != ScopeSpace {
		var inSpace map[id.RoomID]struct{}
		if scope.Kind == ScopeHome && s.HomeHidesSpaceRooms {
			inSpace = s.roomsInAnySpaceLocked()
		}
		for _, r := range s.Rooms {
			if r == nil || r.IsSpace {
				continue
			}
			if scope.Kind == ScopeDirect && !isDMsRoom(r) {
				continue
			}
			if _, hidden := inSpace[r.ID]; !hidden {
				addRoom(r)
			}
		}
		return list
	}

	children := make(map[id.RoomID]bool, len(s.SpaceEdges[parent]))
	for _, child := range s.SpaceEdges[parent] {
		if child == "" || child == parent || children[child] {
			continue
		}
		children[child] = true
		r := s.Rooms[child]
		if r == nil {
			continue
		}
		if r.IsSpace {
			cp := *r
			cp.Preview = MessagePreview{}
			list.Spaces = append(list.Spaces, &cp)
		} else {
			addRoom(r)
		}
	}
	list.Discovery = s.discoveryPhaseLocked(parent)
	if !filter.narrowsToActivity() {
		for _, ch := range s.SpaceHierarchy[parent] {
			if s.Rooms[ch.ID] != nil {
				continue
			}
			if _, invited := s.Invites[ch.ID]; invited {
				continue
			}
			ch.Via = slices.Clone(ch.Via)
			list.Unjoined = append(list.Unjoined, ch)
		}
	}
	return list
}
