// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package timeline owns reading position and paging for one open conversation.
package timeline

import (
	"context"

	"pingwink/internal/state"
)

type Reader struct {
	ctx      context.Context
	cancel   context.CancelFunc
	view     *state.TimelineView
	snapshot *state.TimelineSnapshot
	marker   boundary
	position Placement
	pending  *Movement
	retry    *Movement
	lookup   *Lookup
	pages    [2]pageState
}

// Open binds a reader to the current sign-in and joined room, never to a scope path.
func Open(parent context.Context, store *state.Store, target state.TimelineTarget) *Reader {
	if parent.Err() != nil {
		return nil
	}
	view := store.BindTimeline(target)
	if view == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(parent)
	r := &Reader{ctx: ctx, cancel: cancel, view: view}
	if !r.Refresh() {
		return nil
	}
	return r
}

func (r *Reader) Close() {
	r.cancel()
	r.resetPages()
	r.snapshot = nil
	r.Interrupt()
	r.marker = boundary{}
}

func (r *Reader) Snapshot() *state.TimelineSnapshot {
	if r.ctx.Err() != nil {
		return nil
	}
	return r.snapshot
}

// View and Context are immutable for the task. Workers must not rebind by room ID.
func (r *Reader) View() *state.TimelineView { return r.view }
func (r *Reader) Context() context.Context  { return r.ctx }

// Current checks ownership without advancing a stream or consuming a movement.
func (r *Reader) Current() bool {
	s := r.Snapshot()
	return s != nil && r.view.Current(s.Stream)
}

func (r *Reader) Item(snapshot *state.TimelineSnapshot, index int) (state.TimelineItem, bool) {
	if snapshot == nil || snapshot != r.Snapshot() {
		return state.TimelineItem{}, false
	}
	return r.view.Item(snapshot, index)
}

// Refresh changes the stream without carrying over a page request or a scroll command.
func (r *Reader) Refresh() bool {
	if r.ctx.Err() != nil {
		return false
	}
	old := r.snapshot
	next := r.view.Snapshot(old)
	// A thread opening is a task boundary even when the root ID is unchanged.
	if next == nil || old != nil && old.Stream.Thread != "" && old.Stream != next.Stream {
		r.Close()
		return false
	}
	if next == old {
		return true
	}
	r.snapshot = next
	if old == nil || next.Stream != old.Stream {
		pending := r.pending
		r.resetPages()
		r.Interrupt()
		if old == nil {
			r.marker = boundary{}
			r.marker.seed(next)
			r.restore()
		} else if pending != nil && !pending.Explicit() && next.Stream.Focus != "" {
			target := pending.placement.Event
			if pending.placement.Unread {
				target = r.marker.after
			}
			if next.Stream.Focus == target {
				r.request(pending.placement)
			}
		}
		return true
	}
	r.marker.seed(next)
	if old.Index != next.Index {
		r.reconcile(old.Index, next.Index)
	}
	if r.lookup != nil && r.lookup.day.IsZero() && r.lookup.move.missing() == "" {
		r.cancelLookup()
	}
	return true
}
