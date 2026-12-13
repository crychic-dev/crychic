// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"math"
	"time"

	"maunium.net/go/mautrix/id"
)

// Reading keeps a viewport change separate from evidence of reading. Without
// Through the owner can remember a position but cannot acknowledge an event.
type Reading struct {
	Anchor  id.EventID
	Offset  float32
	Through id.EventID
	End     bool
}

func (e TimelineEntry) Confirmed() bool {
	return !e.Pending && len(e.EventID) > 1 && e.EventID[0] == '$'
}

func (e TimelineEntry) Incoming() bool {
	return e.Confirmed() && !e.Own && e.Sender != ""
}

// Valid checks projected identity, not the authority to install a change.
func (p Reading) Valid(s *TimelineSnapshot) bool {
	if s == nil || s.Index == nil || math.IsNaN(float64(p.Offset)) || math.IsInf(float64(p.Offset), 0) {
		return false
	}
	if s.Stream.Thread != "" || s.Stream.Focus != "" {
		if p.Anchor != "" || p.Through == "" {
			return false
		}
	}
	if s.Stream.Focus != "" && p.End || s.Stream.Thread != "" && !p.End {
		return false
	}
	if p.Anchor != "" {
		i, ok := s.Index.Find(p.Anchor)
		if !ok || !s.Index.At(i).Confirmed() {
			return false
		}
	}
	if p.Through != "" {
		i, ok := s.Index.Find(p.Through)
		if !ok || p.Through == s.Stream.Thread || !s.Index.At(i).Incoming() {
			return false
		}
		if p.End && p.Through != s.Index.lastIncoming {
			return false
		}
	}
	return p.Anchor != "" || p.Through != "" || p.End
}

// SameMembership identifies a re-opened view without equating a rejoin.
func (v *TimelineView) SameMembership(other *TimelineView) bool {
	return v != nil && other != nil && v.token != nil && v.token == other.token && v.target == other.target
}

// MatchesLocked rechecks a measurement without recursively locking the store.
func (v *TimelineView) MatchesLocked(st *Store, s *TimelineSnapshot) bool {
	if v == nil || v.store != st || s == nil || s.view != v {
		return false
	}
	now, _ := v.streamLocked()
	return now.view == v && now.Stream == s.Stream && now.Revision == s.Revision
}

// UnreadState detects changes that do not replace the measured rows, such
// as a new thread notification while a main receipt is in flight.
type UnreadState struct {
	Counts        UnreadCounts
	Main          int
	Marked        bool
	Activity      time.Time
	Live, Threads uint64
}

func (s *Store) UnreadStateLocked(room id.RoomID) UnreadState {
	r := s.Rooms[room]
	if r == nil {
		return UnreadState{}
	}
	return UnreadState{
		Counts: UnreadCounts{Messages: r.UnreadMessages, Notifications: r.UnreadNotifs, Highlights: r.UnreadHighlights},
		Main:   r.UnreadMainMessages, Marked: r.MarkedUnread, Activity: r.SortingTimestamp,
		Live: s.TimelineRev[room], Threads: s.ThreadsRev[room],
	}
}

// StreamUnreadLocked isolates the stream's contribution to the aggregate.
// Another stream can finish reading concurrently.
func (s *Store) StreamUnreadLocked(target TimelineTarget) UnreadCounts {
	threads := s.ThreadUnread[target.Room]
	if target.Thread != "" {
		return threads[target.Thread]
	}
	r := s.Rooms[target.Room]
	var other UnreadCounts
	for _, counts := range threads {
		other = other.Add(counts)
	}
	return UnreadCounts{
		Messages:      max(0, r.UnreadMessages-other.Messages),
		Notifications: max(0, r.UnreadNotifs-other.Notifications),
		Highlights:    max(0, r.UnreadHighlights-other.Highlights),
	}
}

func (s *Store) CatchUpLocked(target TimelineTarget, before UnreadCounts) bool {
	if before == (UnreadCounts{}) || before != s.StreamUnreadLocked(target) {
		return false
	}
	r := s.Rooms[target.Room]
	if target.Thread != "" {
		delete(s.ThreadUnread[target.Room], target.Thread)
		s.ThreadsRev[target.Room]++
	} else {
		r.UnreadMainMessages = 0
	}
	r.UnreadMessages = max(0, r.UnreadMessages-before.Messages)
	r.UnreadNotifs = max(0, r.UnreadNotifs-before.Notifications)
	r.UnreadHighlights = max(0, r.UnreadHighlights-before.Highlights)
	s.RebuildSpacesLocked()
	return true
}

// ApplyReadingLocked returns separate storage, local progress and receipt
// decisions. A thread never writes the live room's position.
func (v *TimelineView) ApplyReadingLocked(st *Store, s *TimelineSnapshot, p Reading) (changed, advanced, receipt bool) {
	if !v.MatchesLocked(st, s) || !p.Valid(s) {
		return
	}
	if s.Stream.Thread != "" {
		return false, false, true
	}
	room := s.Stream.Room
	if p.End {
		changed = st.SetScrollAnchorLocked(room, "", 0)
	} else if p.Anchor != "" {
		changed = st.SetScrollAnchorLocked(room, p.Anchor, p.Offset)
	}
	if p.Through == "" {
		return
	}
	i, _ := s.Index.Find(p.Through)
	e := s.Index.At(i)
	pos := st.ReadPositions[room]
	if j, found := s.Index.Find(pos.EventID); found {
		advanced = i > j
	} else {
		advanced = pos.EventID == "" || !pos.Timestamp.IsZero() && e.Time.After(pos.Timestamp)
	}
	if advanced {
		pos.EventID, pos.Timestamp = e.EventID, e.Time
		st.ReadPositions[room] = pos
		changed = true
	}
	receipt = p.End && pos.EventID == p.Through
	return
}
