// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func roomIDValid(room id.RoomID) bool {
	return len(room) > 1 && len(room) <= 255 && room[0] == '!' && !strings.ContainsAny(string(room), " \r\n\t\x00")
}

func linkServers(content []byte) []string {
	var link struct {
		Via []string `json:"via"`
	}
	if json.Unmarshal(content, &link) != nil {
		return nil
	}
	return slices.DeleteFunc(link.Via, func(server string) bool { return !id.ValidateServerName(server) })
}

func applySpaceLinksLocked(st *state.Store, sync *jsoncmd.SyncComplete) {
	for parent, edges := range sync.SpaceEdges {
		if !roomIDValid(parent) {
			continue
		}
		children := make([]id.RoomID, 0, len(edges))
		seen := make(map[id.RoomID]bool, len(edges))
		for _, edge := range edges {
			if edge == nil || edge.ChildEventRowID == 0 || edge.ChildID == parent || !roomIDValid(edge.ChildID) || seen[edge.ChildID] {
				continue
			}
			children = append(children, edge.ChildID)
			seen[edge.ChildID] = true
		}
		st.DropDiscoveryLocked(parent)
		st.SpaceEdges[parent] = children
	}

	// hicli may omit the map key when deleting the final database edge.
	// Only the designated current state rows may revoke a link, not backfill.
	for parent, room := range sync.Rooms {
		if room == nil || !roomIDValid(parent) {
			continue
		}
		changed := room.State[event.StateSpaceChild]
		if len(changed) == 0 {
			continue
		}
		st.DropDiscoveryLocked(parent)
		removed := make(map[id.RoomID]bool)
		for _, ev := range room.Events {
			if ev == nil || ev.Type != event.StateSpaceChild.Type || ev.StateKey == nil || ev.RowID == 0 || changed[*ev.StateKey] != ev.RowID {
				continue
			}
			if len(linkServers(ev.Content)) == 0 {
				removed[id.RoomID(*ev.StateKey)] = true
			}
		}
		if len(removed) != 0 {
			st.SpaceEdges[parent] = slices.DeleteFunc(st.SpaceEdges[parent], func(child id.RoomID) bool { return removed[child] })
		}
	}
}

type parentClaim struct {
	parent id.RoomID
	sender id.UserID
}

func (s *Service) addSpaceRelations(ctx context.Context, d *RoomDetails, claims []parentClaim) {
	parents := make(map[id.RoomID]string)
	var pending []parentClaim
	s.store.WithRLock(func(st *state.Store) {
		if st.Rooms[d.ID] == nil {
			return
		}
		for parent, children := range st.SpaceEdges {
			if sp := st.Rooms[parent]; sp != nil && sp.IsSpace && parent != d.ID && slices.Contains(children, d.ID) {
				parents[parent] = sp.Name
			}
		}
		for _, claim := range claims {
			if sp := st.Rooms[claim.parent]; sp == nil || !sp.IsSpace || claim.parent == d.ID {
				continue
			}
			if _, linked := parents[claim.parent]; !linked {
				pending = append(pending, claim)
			}
		}
		if d.IsSpace {
			d.ChildRooms, d.ChildSpaces = visibleChildren(st, d.ID)
		}
	})
	// Resolving power levels can read the database, outside the store lock.
	for _, claim := range pending {
		pl := s.roomPowerLevels(ctx, claim.parent)
		if pl == nil || claim.sender == "" || pl.GetUserLevel(claim.sender) < pl.GetEventLevel(event.StateSpaceChild) {
			continue
		}
		s.store.WithRLock(func(st *state.Store) {
			if sp := st.Rooms[claim.parent]; sp != nil && sp.IsSpace && st.Rooms[d.ID] != nil {
				parents[claim.parent] = sp.Name
			}
		})
	}
	for parent := range parents {
		d.ParentSpaceIDs = append(d.ParentSpaceIDs, parent)
	}
	slices.Sort(d.ParentSpaceIDs)
	for _, parent := range d.ParentSpaceIDs {
		name := parents[parent]
		if name == "" {
			name = string(parent)
		}
		d.ParentSpaces = append(d.ParentSpaces, name)
	}
}

func visibleChildren(st *state.Store, parent id.RoomID) (rooms, spaces int) {
	visible := make(map[id.RoomID]bool)
	for _, child := range st.SpaceHierarchy[parent] {
		visible[child.ID] = child.IsSpace
	}
	for _, child := range st.SpaceEdges[parent] {
		if r := st.Rooms[child]; r != nil {
			visible[child] = r.IsSpace
		} else if invite, ok := st.Invites[child]; ok {
			visible[child] = invite.IsSpace
		}
	}
	for _, space := range visible {
		if space {
			spaces++
		} else {
			rooms++
		}
	}
	return rooms, spaces
}
