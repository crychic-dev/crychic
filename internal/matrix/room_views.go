// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"maps"
	"slices"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

// Each change publishes a new snapshot. Readers can keep it across I/O.
type roomViews struct {
	openRooms    map[id.RoomID]bool
	visibleRooms []id.RoomID
	readingRoom  id.RoomID
}

func roomsForPanes(panes []mxmodel.RoomView) roomViews {
	v := roomViews{openRooms: make(map[id.RoomID]bool, len(panes))}
	for _, pane := range panes {
		v.openRooms[pane.RoomID] = true
		if pane.Visible {
			v.visibleRooms = append(v.visibleRooms, pane.RoomID)
			if pane.Reading {
				v.readingRoom = pane.RoomID
			}
		}
	}
	slices.Sort(v.visibleRooms)
	v.visibleRooms = slices.Compact(v.visibleRooms)
	return v
}

func (v roomViews) readingFirst(rooms []id.RoomID) []id.RoomID {
	if i := slices.Index(rooms, v.readingRoom); i > 0 {
		rooms = slices.Clone(rooms)
		copy(rooms[1:i+1], rooms[:i])
		rooms[0] = v.readingRoom
	}
	return rooms
}

func (v roomViews) openByPriority() []id.RoomID {
	return v.readingFirst(slices.Sorted(maps.Keys(v.openRooms)))
}

func (s *Service) roomViews() roomViews {
	s.view.mu.Lock()
	defer s.view.mu.Unlock()
	return s.view.rooms
}

// SetRoomView replaces only this pane's registration. The last pane to become
// visible and reading wins until it stops reading or closes.
func (s *Service) SetRoomView(pane mxmodel.RoomView) {
	if s == nil || pane.PaneID == "" {
		return
	}
	v := &s.view
	v.mu.Lock()
	defer v.mu.Unlock()
	i := slices.IndexFunc(v.panes, func(p mxmodel.RoomView) bool { return p.PaneID == pane.PaneID })
	var previous id.RoomID
	if i >= 0 {
		if v.panes[i] == pane {
			return
		}
		previous = v.panes[i].RoomID
		if previous != pane.RoomID && s.store != nil {
			s.store.WithTrackedLock(func(st *state.Store) { st.ClosePaneLocked(previous, pane.PaneID) })
		}
		if previous != pane.RoomID || !pane.Visible {
			s.presence.ReleasePane(previous, pane.PaneID)
		}
		v.panes = slices.Delete(v.panes, i, i+1)
	} else if pane.RoomID == "" {
		return
	}
	if pane.RoomID != "" {
		v.panes = append(v.panes, pane)
	}
	v.rooms = roomsForPanes(v.panes)
	s.updateSubscriptionsLocked()
	if previous != "" && !v.rooms.openRooms[previous] {
		go s.evictInactiveRoomsAsync()
	}
}

// Select victims only after taking the view lock so a reopened pane stays pinned.
func (s *Service) evictInactiveRoomsAsync() {
	s.view.mu.Lock()
	defer s.view.mu.Unlock()
	s.evictInactiveRoomsLocked(s.timeline.trim(s.view.rooms.openRooms))
}

func (s *Service) ClearRoomView(paneID string) {
	s.SetRoomView(mxmodel.RoomView{PaneID: paneID})
}
