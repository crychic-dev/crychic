// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"context"
	"slices"
	"time"

	"maunium.net/go/mautrix/id"
)

type DiscoveryPhase uint8

const (
	DiscoveryIdle DiscoveryPhase = iota
	DiscoveryLoading
	DiscoveryLoaded
	DiscoveryFailed
	DiscoveryDenied
)

// Discovery identifies one load, including across a leave and rejoin of the same space.
type Discovery struct {
	parent  id.RoomID
	owner   id.UserID
	device  id.DeviceID
	phase   DiscoveryPhase
	expires time.Time
	cancel  context.CancelFunc
}

func (s *Store) discoveryPhaseLocked(parent id.RoomID) DiscoveryPhase {
	if load := s.discovery[parent]; load != nil {
		return load.phase
	}
	if _, ok := s.SpaceHierarchy[parent]; ok {
		return DiscoveryLoaded
	}
	return DiscoveryIdle
}

// StartDiscoveryLocked reserves a joined space and takes ownership of cancel on success.
func (s *Store) StartDiscoveryLocked(parent id.RoomID, retry bool, now time.Time, cancel context.CancelFunc) *Discovery {
	if !s.Account.LoggedIn || s.Account.UserID == "" || !s.joinedSpaceLocked(parent) {
		return nil
	}
	if last := s.discovery[parent]; last != nil {
		switch last.phase {
		case DiscoveryLoading:
			return nil
		case DiscoveryLoaded:
			if now.Before(last.expires) {
				return nil
			}
		case DiscoveryFailed, DiscoveryDenied:
			if !retry {
				return nil
			}
		}
	}
	if s.discovery == nil {
		s.discovery = make(map[id.RoomID]*Discovery)
	}
	load := &Discovery{parent: parent, owner: s.Account.UserID, device: s.Account.DeviceID, phase: DiscoveryLoading, cancel: cancel}
	s.discovery[parent] = load
	delete(s.SpaceHierarchy, parent)
	return load
}

// FinishDiscoveryLocked transfers a complete result only to the session that requested it.
func (s *Store) FinishDiscoveryLocked(load *Discovery, phase DiscoveryPhase, rooms []SpaceChildRoom, now time.Time) bool {
	if load == nil || s.discovery[load.parent] != load || load.phase != DiscoveryLoading {
		return false
	}
	if !s.Account.LoggedIn || s.Account.UserID != load.owner || s.Account.DeviceID != load.device || !s.joinedSpaceLocked(load.parent) {
		s.DropDiscoveryLocked(load.parent)
		return false
	}
	load.cancel()
	load.cancel = nil
	switch phase {
	case DiscoveryLoaded:
		// A lagging homeserver must not resurrect a link already removed by sync.
		if edges, known := s.SpaceEdges[load.parent]; known {
			allowed := make(map[id.RoomID]bool, len(edges))
			for _, child := range edges {
				allowed[child] = true
			}
			filtered := rooms[:0]
			for _, room := range rooms {
				if allowed[room.ID] {
					filtered = append(filtered, room)
				}
			}
			clear(rooms[len(filtered):])
			rooms = filtered
		}
		s.SpaceHierarchy[load.parent] = rooms
		load.expires = now.Add(2 * time.Minute)
	case DiscoveryDenied, DiscoveryFailed:
	default:
		delete(s.discovery, load.parent)
		return false
	}
	load.phase = phase
	return true
}

// DropDiscoveryLocked revokes cached results and cancels any pending load.
func (s *Store) DropDiscoveryLocked(parent id.RoomID) {
	if load := s.discovery[parent]; load != nil && load.cancel != nil {
		load.cancel()
	}
	delete(s.discovery, parent)
	delete(s.SpaceHierarchy, parent)
}

// RevokeDiscoveryLocked forgets results obtained under the previous membership.
func (s *Store) RevokeDiscoveryLocked(left []id.RoomID) {
	removed := make(map[id.RoomID]bool, len(left))
	for _, room := range left {
		removed[room] = true
		s.DropDiscoveryLocked(room)
	}
	for parent := range s.discovery {
		children, known := s.SpaceEdges[parent]
		if !known || slices.ContainsFunc(children, func(child id.RoomID) bool { return removed[child] }) {
			s.DropDiscoveryLocked(parent)
		}
	}
}

func (s *Store) ClearDiscoveryLocked() {
	for parent := range s.discovery {
		s.DropDiscoveryLocked(parent)
	}
	clear(s.SpaceHierarchy)
}
