// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// Freeze the visit boundary even as receipts and incoming events change the live counts.
type boundary struct {
	seeded        bool
	after, before id.EventID
	stamp         time.Time
	count         int
	tail          id.EventID
}

func (b *boundary) seed(s *state.TimelineSnapshot) {
	if !b.seeded {
		if s.Index.Len() == 0 && s.Unread == 0 {
			return
		}
		b.seeded = true
		if s.Unread <= 0 {
			return
		}
		if s.Stream.Thread == "" && (s.Position.EventID != "" || !s.Position.Timestamp.IsZero()) {
			b.after = s.LastRead
			if b.after == "" {
				b.after = s.Position.EventID
			}
			if b.after == s.Position.EventID {
				b.stamp = s.Position.Timestamp
			}
			if b.after != "" || !b.stamp.IsZero() {
				return
			}
		}
		b.count = s.Unread
	}
	if b.count == 0 || b.before != "" || b.waiting(s) {
		return
	}
	// A count by itself is relative to the opening tail, not the newest incoming event.
	var last int
	if b.tail != "" {
		var found bool
		last, found = s.Index.Find(b.tail)
		if !found {
			return
		}
	} else {
		last = s.Index.Len() - 1
	}
	left := b.count
	for i := last; i >= 0; i-- {
		e := s.Index.At(i)
		if e.Pending || e.EventID == s.Stream.Thread {
			continue
		}
		if b.tail == "" {
			b.tail = e.EventID
		}
		left--
		if left == 0 {
			b.before = e.EventID
			return
		}
	}
}

func (b *boundary) waiting(s *state.TimelineSnapshot) bool {
	return s.Stream.Thread != "" && s.LoadingOlder && b.tail == ""
}

// UnreadAt reports the first event under the divider, or -1 outside the loaded window.
func (r *Reader) UnreadAt() int {
	s := r.Snapshot()
	if s == nil {
		return -1
	}
	b := r.marker
	if b.before != "" {
		if i, ok := s.Index.Find(b.before); ok {
			return i
		}
		return -1
	}
	at, ok := s.Index.Find(b.after)
	if !ok {
		if b.stamp.IsZero() {
			return -1
		}
		at = s.Index.Len() - 1
		for at >= 0 {
			e := s.Index.At(at)
			if !e.Pending && !e.Time.After(b.stamp) {
				break
			}
			at--
		}
		if at < 0 && s.Older {
			return -1
		}
	}
	for i := at + 1; i < s.Index.Len(); i++ {
		if !s.Index.At(i).Pending {
			return i
		}
	}
	return -1
}
