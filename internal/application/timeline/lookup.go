// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"context"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// Jump requests a local placement or a main-timeline context lookup.
func (r *Reader) Jump(event id.EventID) bool {
	s := r.Snapshot()
	if s == nil || len(event) < 2 || event[0] != '$' || !r.view.Matches(s) {
		return false
	}
	i, found := s.Index.Find(event)
	if found && s.Index.At(i).Pending || !found && s.Stream.Thread != "" {
		return false
	}
	r.Interrupt()
	r.request(Placement{Event: event})
	r.pending.kind = jump
	return true
}

// Explicit distinguishes a jump highlight from an anchor, unread restore or reflow.
func (m *Movement) Explicit() bool { return m.kind == jump }

// ReturnToLive dismisses only the focused stream the user acted on.
func (r *Reader) ReturnToLive(dismiss func(state.TimelineStream) bool) bool {
	s := r.Snapshot()
	if s == nil || !r.view.Current(s.Stream) {
		return false
	}
	if s.Stream.Focus != "" {
		if dismiss == nil || !dismiss(s.Stream) || !r.Refresh() || r.snapshot.Stream.Focus != "" {
			return false
		}
	}
	r.Interrupt()
	r.request(Placement{End: true})
	return true
}

// Lookup authorizes one attempt to recover an event outside the reading window.
type Lookup struct {
	move   *Movement
	stream state.TimelineStream
	event  id.EventID
	day    time.Time
	ctx    context.Context
	cancel context.CancelFunc
}

func (l *Lookup) View() *state.TimelineView    { return l.move.reader.View() }
func (l *Lookup) Day() time.Time               { return l.day }
func (l *Lookup) Explicit() bool               { return l.move.Explicit() }
func (l *Lookup) Context() context.Context     { return l.ctx }
func (l *Lookup) Stream() state.TimelineStream { return l.stream }
func (l *Lookup) Event() id.EventID            { return l.event }
func (l *Lookup) Marker() bool                 { return l.move.placement.Unread }

func (r *Reader) BeginLookup() *Lookup {
	m := r.Pending()
	if m == nil || r.lookup != nil || r.snapshot.Stream.Thread != "" {
		return nil
	}
	event := m.Missing()
	if len(event) < 2 || event[0] != '$' {
		return nil
	}
	return r.startLookup(event, time.Time{})
}

// BeginDate reserves the same movement slot as an event jump, before the
// timestamp request has identified an event. A thread has no main context.
func (r *Reader) BeginDate(day time.Time) *Lookup {
	s := r.Snapshot()
	if day.IsZero() || s == nil || s.Stream.Thread != "" || !r.view.Matches(s) {
		return nil
	}
	r.Interrupt()
	r.request(Placement{})
	r.pending.kind = jump
	return r.startLookup("", day)
}

func (r *Reader) startLookup(event id.EventID, day time.Time) *Lookup {
	ctx, cancel := context.WithCancel(r.ctx)
	r.lookup = &Lookup{move: r.pending, stream: r.snapshot.Stream, event: event, day: day, ctx: ctx, cancel: cancel}
	return r.lookup
}

func (r *Reader) cancelLookup() {
	if r.lookup != nil {
		r.lookup.cancel()
		r.lookup = nil
	}
}

func (l *Lookup) current() bool {
	r := l.move.reader
	return l.ctx.Err() == nil && r.lookup == l && r.Refresh() && r.lookup == l &&
		r.snapshot.Stream == l.stream && r.view.Current(l.stream)
}

// Cancel abandons only this lookup, without an error or a fallback movement.
func (l *Lookup) Cancel() {
	if l.current() {
		l.move.reader.Interrupt()
	}
}

// Accept installs a prepared window on the owner queue, never from the fetching worker.
func (l *Lookup) Accept(install func() (event id.EventID, firstUnread bool)) bool {
	if !l.current() {
		return false
	}
	r := l.move.reader
	event, firstUnread := install()
	if event == "" {
		l.Cancel()
		return false
	}
	r.Interrupt()
	if !r.Refresh() {
		return false
	}
	s := r.snapshot
	i, found := s.Index.Find(event)
	if !found || s.Index.At(i).Pending || s.Stream.Focus != "" && s.Stream.Focus != event {
		return false
	}
	p := l.move.placement
	if p.Unread {
		if firstUnread {
			r.marker.before = event
		} else {
			r.marker.after = event
		}
		if r.UnreadAt() < 0 {
			p = Placement{Event: event}
		}
	} else {
		if event != p.Event {
			p.Offset = 0
		}
		p.Event = event
	}
	r.request(p)
	if l.move.Explicit() {
		r.pending.kind = jump
	}
	return true
}

func (r *Reader) fallback(m *Movement) {
	r.Interrupt()
	r.retry = m
	r.request(Placement{})
	r.pending.kind = oldest
}

func (r *Reader) CanRetryRestore() bool {
	return r.retry != nil && r.Snapshot() != nil && r.view.Current(r.snapshot.Stream)
}

// Fail preserves the current viewport on an explicit jump, even when the target is gone.
func (l *Lookup) Fail() bool {
	if !l.current() {
		return false
	}
	r := l.move.reader
	if l.move.Explicit() {
		r.Interrupt()
	} else {
		r.fallback(l.move)
	}
	return true
}
