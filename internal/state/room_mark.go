// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"time"

	"maunium.net/go/mautrix/id"
)

// A RoomMark is a single menu decision, not a timeline visit. Replacing the
// room metadata does not invalidate it, but leaving and rejoining does.
type RoomMark struct {
	view     *TimelineView
	serial   uint64
	unread   bool
	before   UnreadState
	position ReadPosition
}

func (s *Store) PrepareRoomMark(room id.RoomID, unread bool) *RoomMark {
	v := s.BindTimeline(TimelineTarget{Room: room})
	s.mu.Lock()
	defer s.mu.Unlock()
	if !v.JoinedLocked(s) || !s.Account.Verified || s.Rooms[room].IsUnread() == unread {
		return nil
	}
	v.token.mark++
	return &RoomMark{view: v, serial: v.token.mark, unread: unread, before: s.UnreadStateLocked(room), position: s.ReadPositions[room]}
}

func (m *RoomMark) Room() id.RoomID { return m.view.target.Room }
func (m *RoomMark) Unread() bool    { return m.unread }
func (m *RoomMark) HasCounts() bool { return m.before.Counts != (UnreadCounts{}) }

func (m *RoomMark) CurrentLocked(s *Store) bool {
	return m != nil && m.view.JoinedLocked(s) && m.serial == m.view.token.mark && s.Account.Verified && s.UnreadStateLocked(m.Room()) == m.before
}

func (m *RoomMark) Current(s *Store) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return m.CurrentLocked(s)
}

// ApplyLocked requires current authority. Only an untouched watermark can
// advance here. Scrolling during the request always keeps its new anchor.
func (m *RoomMark) ApplyLocked(s *Store, main id.EventID, stamp time.Time) bool {
	room := m.Room()
	s.Rooms[room].SetMarkedUnread(m.unread)
	s.RebuildSpacesLocked()
	if m.unread {
		return false
	}
	s.SetThreadUnreadLocked(room, nil)
	pos := s.ReadPositions[room]
	if main == "" || pos.EventID != m.position.EventID || !pos.Timestamp.Equal(m.position.Timestamp) {
		return false
	}
	return s.AdvanceReadPositionLocked(room, &Message{RoomID: room, EventID: main, Timestamp: stamp})
}
