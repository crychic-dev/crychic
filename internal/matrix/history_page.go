// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"slices"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// Only this direction's edge belongs to the request. New messages or a
// simultaneous page at the other edge need not cancel it.
type historyEdge struct {
	token   string
	row     database.TimelineRowID
	initial bool
}

func (o historyOrigin) edgeLocked(st *state.Store, forward bool) (historyEdge, []*state.Message, bool) {
	room := o.stream.Room
	switch {
	case o.stream.Focus != "":
		f := st.FocusedTimelines[room]
		if forward {
			return historyEdge{token: f.EndToken}, f.Messages, !f.LoadingNewer && f.HistoryEnd != state.HistoryReached && f.EndToken != ""
		}
		return historyEdge{token: f.StartToken}, f.Messages, !f.LoadingOlder && f.HistoryStart != state.HistoryReached && f.StartToken != ""
	case forward:
		return historyEdge{}, nil, false
	case o.stream.Thread != "":
		t := st.ThreadTimelines[room]
		return historyEdge{token: t.NextBatch}, t.Messages, !t.LoadingOlder && t.HistoryStart != state.HistoryReached && t.NextBatch != ""
	default:
		r := st.Rooms[room]
		list := st.Timelines[room]
		row, _ := earliestTimelineRowID(list)
		return historyEdge{row: row, initial: r.HistoryStart == state.HistoryUnknown}, list, !r.LoadingOlder && r.HistoryStart != state.HistoryReached
	}
}

// PreparedPage contains only detached data until the reader accepts this
// direction. It cannot clear loading flags set by another operation.
type PreparedPage struct {
	historyBatch
	forward  bool
	start    historyEdge
	next     string
	more     bool
	messages []*state.Message
	receipts []state.Receipt
}

func (a *SignIn) PrepareHistoryPage(parent context.Context, view *state.TimelineView, stream state.TimelineStream, forward bool) (*PreparedPage, error) {
	o := historyOrigin{a, view, stream}
	if parent.Err() != nil || !o.current() {
		return nil, context.Canceled
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	p := &PreparedPage{historyBatch: o.batch(parent), forward: forward}
	var known map[id.EventID]bool
	a.service.store.WithRLock(func(st *state.Store) {
		if !view.CurrentLocked(st, stream) {
			return
		}
		edge, list, ok := o.edgeLocked(st, forward)
		if !ok {
			return
		}
		p.start = edge
		p.threadsRev = st.ThreadsRev[stream.Room]
		known = make(map[id.EventID]bool, len(list))
		for _, m := range list {
			if m != nil {
				known[m.EventID] = true
			}
		}
	})
	if known == nil {
		return nil, context.Canceled
	}
	ctx = mautrix.WithMaxRetries(ctx, 0)
	var err error
	if stream.Thread == "" && stream.Focus == "" {
		err = p.live(ctx, known)
	} else {
		err = p.manual(ctx, known)
	}
	if ctx.Err() != nil || !p.authorized() || !o.current() {
		return nil, context.Canceled
	}
	if err != nil {
		// A failure belongs only to the edge that issued the request.
		// Successful results recheck that edge in Install instead.
		if !p.edgeCurrent() {
			return nil, context.Canceled
		}
		return nil, err
	}
	return p, nil
}

func (p *PreparedPage) edgeCurrent() bool {
	o := p.origin
	var current bool
	o.account.service.store.WithRLock(func(st *state.Store) {
		if o.view.CurrentLocked(st, o.stream) {
			edge, _, ok := o.edgeLocked(st, p.forward)
			current = ok && edge == p.start
		}
	})
	return current
}

func (p *PreparedPage) convert(ctx context.Context, known map[id.EventID]bool, events, related []*database.Event) {
	stream := p.origin.stream
	src := p.source(related, events)
	for _, ev := range events {
		if ev == nil || ev.RoomID != stream.Room || len(ev.ID) < 2 || ev.ID[0] != '$' || known[ev.ID] || threadRootOf(ev) != stream.Thread || ev.ID == stream.Thread {
			continue
		}
		if m := src.message(ctx, ev); m != nil && !m.IsPending && m.ThreadRoot == stream.Thread {
			p.messages = append(p.messages, m)
			known[ev.ID] = true
		}
	}
	if len(p.messages) > 0 || !p.more {
		p.summariesFor(ctx, src)
	}
}

func (p *PreparedPage) manual(ctx context.Context, known map[id.EventID]bool) error {
	o := p.origin
	direction, limit := mautrix.DirectionBackward, focusedPaginateLimit
	if p.forward {
		direction = mautrix.DirectionForward
	}
	if o.stream.Thread != "" {
		limit = threadPageLimit
	}
	seen := make(map[string]bool)
	token := p.start.token
	for ctx.Err() == nil && p.authorized() && o.current() {
		seen[token] = true
		resp, err := o.account.hi.PaginateManual(ctx, o.stream.Room, o.stream.Thread, token, direction, limit)
		if err != nil {
			return err
		}
		p.next = resp.NextBatch
		if seen[p.next] {
			p.next = ""
		}
		p.more = p.next != ""
		if !p.forward {
			slices.Reverse(resp.Events)
		}
		p.convert(ctx, known, resp.Events, resp.RelatedEvents)
		if !p.more || len(p.messages) > 0 {
			if o.stream.Thread != "" {
				state.OrderHistoryPage(p.messages, true)
			}
			return nil
		}
		token = p.next
	}
	return context.Canceled
}

func (p *PreparedPage) live(ctx context.Context, known map[id.EventID]bool) error {
	o := p.origin
	h, room := o.account.hi, o.stream.Room
	cursor := p.start.row
	if p.start.initial {
		cursor = 0
	}
	dbRoom, err := h.DB.Room.Get(ctx, room)
	if err != nil {
		return err
	}
	if dbRoom == nil {
		return ErrNoRoomSelected
	}
	seen := map[string]bool{dbRoom.PrevBatch: true}
	for ctx.Err() == nil && p.authorized() && o.current() {
		resp, err := h.Paginate(ctx, room, cursor, 50, false)
		if err != nil {
			return err
		}
		p.more = resp.HasMore
		// hicli owns the live server token. A filtered or duplicate-only
		// chunk can advance it without adding a single local timeline row.
		if resp.FromServer && p.more {
			current, err := h.DB.Room.Get(ctx, room)
			if err != nil {
				return err
			}
			if current == nil {
				return context.Canceled
			}
			p.more = !seen[current.PrevBatch]
			seen[current.PrevBatch] = true
		}
		next := nextPaginationCursor(cursor, resp.Events)
		if !resp.FromServer && next == cursor {
			p.more = false
		}
		p.convert(ctx, known, resp.Events, resp.RelatedEvents)
		p.receipts = append(p.receipts, o.account.service.receiptFacts(room, resp.Receipts)...)
		if !p.more || len(p.messages) > 0 {
			state.OrderHistoryPage(p.messages, false)
			return nil
		}
		cursor = next
	}
	return context.Canceled
}

// Install commits on the owner queue before Page.Finish cancels the ticket.
func (p *PreparedPage) Install() bool {
	if p == nil || p.used || p.origin.account == nil {
		return false
	}
	p.used = true
	o := p.origin
	o.commit(func(st *state.Store) {
		edge, list, ok := o.edgeLocked(st, p.forward)
		if !ok || edge != p.start || !p.authorized() {
			return
		}
		room := o.stream.Room
		bound := state.HistoryReached
		if p.more {
			bound = state.HistoryMore
		}
		switch {
		case o.stream.Focus != "":
			f := st.FocusedTimelines[room]
			// A sync or the opposite lane can have supplied overlapping IDs.
			seen := make(map[id.EventID]bool, len(list))
			for _, m := range list {
				if m != nil {
					seen[m.EventID] = true
				}
			}
			page := slices.DeleteFunc(p.messages, func(m *state.Message) bool { return seen[m.EventID] })
			if p.forward {
				var overlap bool
				f.Messages, overlap = spliceLiveOverlapLocked(append(list, page...), st.Timelines[room], len(list))
				f.EndToken, f.HistoryEnd = p.next, bound
				if overlap {
					f.EndToken, f.HistoryEnd = "", state.HistoryReached
				}
			} else {
				f.Messages = append(page, list...)
				f.StartToken, f.HistoryStart = p.next, bound
			}
			f.Rev++
			p.missing = resolveSliceReplies(f.Messages, nil, nil)
		case o.stream.Thread != "":
			t := st.ThreadTimelines[room]
			st.MergeHistoryLocked(o.stream.TimelineTarget, p.messages)
			t.NextBatch, t.HistoryStart = p.next, bound
			var changed bool
			p.missing = resolveSliceReplies(t.Messages, &changed, nil)
			if changed {
				t.Rev++
			}
		default:
			st.MergeHistoryLocked(o.stream.TimelineTarget, p.messages)
			st.Rooms[room].HistoryStart = bound
			if len(p.receipts) > 0 {
				st.ApplyReceiptsLocked(room, p.receipts)
			} else if len(st.ReadReceipts[room]) > 0 {
				st.SyncTimelineReceiptsLocked(room)
			}
			var changed bool
			p.missing = resolveSliceReplies(st.Timelines[room], &changed, nil)
			if changed {
				st.TimelineRev[room]++
			}
		}
		p.cacheLocked(st)
		p.installed = o
	})
	return p.installed.account != nil
}
