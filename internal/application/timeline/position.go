// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"strings"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// Placement names an event or the live end, with the unread line immediately before Event when requested.
type Placement struct {
	Event       id.EventID
	Offset      float32
	End, Unread bool
}

type moveKind uint8

const (
	reposition moveKind = iota
	initial
	jump
	oldest
)

type Movement struct {
	reader    *Reader
	placement Placement
	kind      moveKind
}

func (r *Reader) request(p Placement) {
	r.cancelLookup()
	r.pending = &Movement{reader: r, placement: p}
}

func (r *Reader) restore() {
	s := r.snapshot
	anchor := id.EventID(strings.TrimPrefix(string(s.Position.ScrollAnchorID), "status-group:"))
	switch {
	case s.Stream.Focus != "":
		if s.Stream.Focus == anchor {
			r.request(Placement{Event: s.Stream.Focus, Offset: s.Position.ScrollAnchorOffset})
		} else if s.Stream.Focus == r.marker.after {
			r.request(Placement{Unread: true})
		} else {
			r.request(Placement{Event: s.Stream.Focus})
		}
	case anchor != "":
		r.request(Placement{Event: anchor, Offset: s.Position.ScrollAnchorOffset})
	case s.Unread > 0 || r.marker.count > 0:
		r.request(Placement{Unread: true})
	default:
		r.request(Placement{End: true})
	}
	r.pending.kind = initial
}

func (r *Reader) Pending() *Movement {
	if r.Snapshot() == nil {
		return nil
	}
	return r.pending
}

func (m *Movement) current() bool {
	r := m.reader
	return r.Pending() == m && r.view.Matches(r.snapshot)
}

// Missing identifies a saved target to fetch after local hydration finishes.
func (m *Movement) Missing() id.EventID {
	if !m.current() {
		return ""
	}
	return m.missing()
}

func (m *Movement) missing() id.EventID {
	r := m.reader
	target := m.placement.Event
	if m.placement.Unread {
		if r.UnreadAt() >= 0 {
			return ""
		}
		target = r.marker.after
	}
	if _, ok := r.snapshot.Index.Find(target); ok {
		return ""
	}
	return target
}

// Resolve consumes a usable move once; unavailable history keeps it pending.
func (m *Movement) Resolve() (Placement, bool) {
	if !m.current() {
		return Placement{}, false
	}
	r := m.reader
	s := r.snapshot
	if s.Index.Len() == 0 || r.lookup != nil && !r.lookup.day.IsZero() {
		return Placement{}, false
	}
	p := m.placement
	if m.kind == oldest {
		p.Event = s.Index.At(0).EventID
	} else if p.Unread {
		if at := r.UnreadAt(); at >= 0 {
			p.Event = s.Index.At(at).EventID
		} else if r.marker.waiting(s) || (s.Older && m.Missing() != "") {
			return Placement{}, false
		} else {
			p = Placement{Event: s.Index.At(0).EventID}
		}
	} else if p.Event != "" {
		if _, ok := s.Index.Find(p.Event); !ok {
			return Placement{}, false
		}
	}
	r.cancelLookup()
	r.pending = nil
	r.position = p
	return p, true
}

// Fallback keeps the original request available for explicit retry without moving to the live end.
func (m *Movement) Fallback() (Placement, bool) {
	if m.Explicit() || m.Missing() == "" || m.reader.snapshot.Index.Len() == 0 {
		return Placement{}, false
	}
	r := m.reader
	r.fallback(m)
	return r.pending.Resolve()
}

func (r *Reader) RetryRestore() bool {
	if !r.CanRetryRestore() {
		return false
	}
	r.request(r.retry.placement)
	r.retry = nil
	r.position = Placement{}
	return true
}

// Editing cancels automatic movement, but the user has not scrolled away
// from the current event. Keep that anchor for a later reflow.
func (r *Reader) Editing() {
	held := r.position
	r.Interrupt()
	if held.Event != "" {
		r.position = held
	}
}

func (r *Reader) Interrupt() {
	r.cancelLookup()
	r.pending = nil
	r.retry = nil
	r.position = Placement{}
}

// Record accepts only the measured snapshot, never a delayed observation of the previous rows.
func (r *Reader) Record(s *state.TimelineSnapshot, event id.EventID, offset float32, end bool) bool {
	if s == nil || r.Snapshot() != s || !r.view.Matches(s) {
		return false
	}
	if _, ok := s.Index.Find(event); !ok {
		return false
	}
	r.cancelLookup()
	r.pending = nil
	r.position = Placement{Event: event, Offset: offset}
	if end && s.Stream.Focus == "" {
		r.position = Placement{End: true}
	}
	return true
}

func (r *Reader) Reflow() {
	if r.Snapshot() != nil && r.pending == nil && r.position != (Placement{}) {
		r.request(r.position)
	}
}

func (r *Reader) reconcile(old, next *state.TimelineIndex) {
	if r.pending != nil && r.position == (Placement{}) {
		if old.Len() == 0 {
			if r.pending.kind == initial && r.lookup == nil {
				r.restore()
			}
			return
		}
		p := r.pending.placement
		if _, ok := old.Find(p.Event); !ok {
			return
		}
		r.position = p
	}
	p := r.position
	if p.End {
		if next.Len() > 0 && (old.Len() == 0 || next.At(next.Len()-1).EventID != old.At(old.Len()-1).EventID) {
			r.request(p)
		}
		return
	}
	if p.Event == "" {
		return
	}
	if _, ok := next.Find(p.Event); ok {
		return
	}
	anchor, ok := old.Find(p.Event)
	if !ok {
		return
	}
	e := old.At(anchor)
	if e.Pending && e.TransactionID != "" {
		for i := 0; i < next.Len(); i++ {
			other := next.At(i)
			if !other.Pending && other.TransactionID == e.TransactionID && other.Sender == e.Sender {
				p.Event = other.EventID
				r.position = p
				r.request(p)
				return
			}
		}
	}
	for distance := 1; distance < old.Len(); distance++ {
		for _, i := range [...]int{anchor + distance, anchor - distance} {
			if i < 0 || i >= old.Len() {
				continue
			}
			event := old.At(i).EventID
			if _, ok := next.Find(event); ok {
				r.position = Placement{Event: event}
				r.request(r.position)
				return
			}
		}
	}
	r.Interrupt()
}
