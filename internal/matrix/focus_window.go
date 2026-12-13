// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/gomuks/pkg/hicli/jsoncmd"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// Stream numbers alone do not identify a membership or a login.
type historyOrigin struct {
	account *SignIn
	view    *state.TimelineView
	stream  state.TimelineStream
}

// Both locks are held, store first. Never re-enter either from a commit.
func (o historyOrigin) currentLocked(st *state.Store) bool {
	return o.account.verifiedLocked(st) && o.view.CurrentLocked(st, o.stream)
}

func (a *SignIn) verifiedLocked(st *state.Store) bool {
	s := a.service
	return s.signIn == a && !s.stopped && !s.loggingOut.Load() && a.ctx.Err() == nil &&
		s.client == a.hi && a.hi.Client == a.client && st.Account.Verified &&
		st.Account.UserID == a.user && st.Account.DeviceID == a.device
}

func (o historyOrigin) current() bool {
	if o.account == nil {
		return false
	}
	s := o.account.service
	var ok bool
	s.store.WithRLock(func(st *state.Store) {
		s.mu.Lock()
		ok = o.currentLocked(st)
		s.mu.Unlock()
	})
	return ok
}

func (o historyOrigin) commit(apply func(*state.Store)) {
	s := o.account.service
	s.store.WithLock(func(st *state.Store) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if o.currentLocked(st) {
			apply(st)
		}
	})
}

type focusKind uint8

const (
	focusEvent focusKind = iota
	focusMarker
	focusDay
)

// PreparedFocus is transferred once from the fetching worker to the reader
// owner. Only Install publishes data; Publish runs after reader acceptance.
type PreparedFocus struct {
	historyBatch
	target      id.EventID
	firstUnread bool
	window      *state.FocusedTimeline
	index       int
}

type historyBatch struct {
	origin     historyOrigin
	done       <-chan struct{}
	ignored    *map[id.UserID]struct{}
	events     []*database.Event
	roots      []id.EventID
	summaries  map[id.EventID]state.ThreadSummary
	threadsRev uint64
	used       bool
	installed  historyOrigin
	missing    []id.EventID
}

func (o historyOrigin) batch(ctx context.Context) historyBatch {
	return historyBatch{origin: o, done: ctx.Done(), ignored: o.account.service.ignoredUsers.Load()}
}

func (p *historyBatch) source(related, ordered []*database.Event) eventSource {
	a, room := p.origin.account, p.origin.stream.Room
	p.events = make([]*database.Event, 0, len(related)+len(ordered))
	src := eventSource{service: a.service, client: a.hi, batch: newEventLRU(cap(p.events))}
	for _, group := range [][]*database.Event{related, ordered} {
		for _, ev := range group {
			if ev != nil && ev.RoomID == room && ev.ID != "" {
				p.events = append(p.events, ev)
				src.batch.Put(ev.RowID, ev)
			}
		}
	}
	return src
}

func (p *historyBatch) summariesFor(ctx context.Context, src eventSource) {
	a, room := p.origin.account, p.origin.stream.Room
	if root := p.origin.stream.Thread; root != "" {
		p.roots = []id.EventID{root}
	} else {
		p.roots = threadRootCandidates(p.events)
	}
	sums, err := src.loadThreadSummaries(ctx, a.db, room, p.roots)
	if err != nil {
		// Failure to read optional metadata is not an empty result.
		p.roots = nil
	} else {
		p.summaries = sums
	}
}

func (p *historyBatch) cacheLocked(st *state.Store) {
	s, room := p.origin.account.service, p.origin.stream.Room
	for _, ev := range p.events {
		if _, cached := s.eventCache.cache.peek(ev.RowID); !cached {
			s.eventCache.Put(ev.RowID, ev)
		}
	}
	if st.ThreadsRev[room] == p.threadsRev {
		st.SetThreadSummariesLocked(room, p.roots, p.summaries)
	}
}

func (p *historyBatch) authorized() bool {
	select {
	case <-p.done:
		return false
	default:
		return p.ignored == p.origin.account.service.ignoredUsers.Load()
	}
}

func (a *SignIn) PrepareFocus(ctx context.Context, view *state.TimelineView, stream state.TimelineStream, target id.EventID, marker bool) (*PreparedFocus, error) {
	kind := focusEvent
	if marker {
		kind = focusMarker
	}
	return (historyOrigin{a, view, stream}).prepare(ctx, target, kind, time.Time{})
}

func (o historyOrigin) prepare(parent context.Context, target id.EventID, kind focusKind, day time.Time) (*PreparedFocus, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	if o.stream.Thread != "" || !o.current() {
		return nil, context.Canceled
	}
	a := o.account
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	if kind == focusDay {
		var err error
		target, err = o.atDay(ctx, day)
		if err != nil {
			return nil, err
		}
	}
	room := o.stream.Room
	p := &PreparedFocus{historyBatch: o.batch(parent)}
	// A replacement may point to a threaded message. Follow at most those
	// two relations, never arbitrary server-provided chains.
	var visited [3]id.EventID
	for depth := range visited {
		if len(target) < 2 || target[0] != '$' || slices.Contains(visited[:depth], target) {
			return nil, errFocusTargetNotRendered
		}
		visited[depth] = target
		if ctx.Err() != nil || !o.current() {
			return nil, context.Canceled
		}
		var live bool
		a.service.store.WithRLock(func(st *state.Store) {
			live = liveTarget(st, room, target)
			p.threadsRev = st.ThreadsRev[room]
		})
		if live {
			p.target = target
			return p, nil
		}
		if kind == focusEvent {
			// A known thread reply need not fetch its own context.
			if ev, _ := a.hi.DB.Event.GetByID(ctx, room, target); ev != nil && threadRootOf(ev) != "" {
				target = threadRootOf(ev)
				continue
			}
		}
		resp, err := a.hi.GetEventContext(ctx, room, target, focusedContextLimit)
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil || !o.current() {
			return nil, context.Canceled
		}
		if resp == nil || resp.Event == nil || resp.Event.ID != target || resp.Event.RoomID != room {
			return nil, errFocusTargetNotRendered
		}
		next, err := p.convert(ctx, resp, kind)
		if err != nil {
			return nil, err
		}
		if next != "" {
			target = next
			continue
		}
		if ctx.Err() != nil || !o.current() {
			return nil, context.Canceled
		}
		return p, nil
	}
	return nil, errFocusTargetNotRendered
}

// convert returns a different target only when its original or thread
// root lies outside this window. Preserve the position of a hidden marker.
func (p *PreparedFocus) convert(ctx context.Context, resp *jsoncmd.EventContextResponse, kind focusKind) (id.EventID, error) {
	room, target := p.origin.stream.Room, resp.Event.ID
	ordered := make([]*database.Event, 0, len(resp.Before)+1+len(resp.After))
	for i := len(resp.Before) - 1; i >= 0; i-- {
		ordered = append(ordered, resp.Before[i])
	}
	ordered = append(ordered, resp.Event)
	ordered = append(ordered, resp.After...)
	src := p.source(resp.RelatedEvents, ordered)
	resolved := target
	if kind == focusEvent {
		switch resp.Event.RelationType {
		case event.RelReplace, event.RelThread:
			resolved = resp.Event.RelatesTo
		}
	}
	msgs := make([]*state.Message, 0, len(ordered))
	seen := make(map[id.EventID]bool, len(ordered))
	pos := 0
	for i, ev := range ordered {
		if i == len(resp.Before) {
			pos = len(msgs)
		}
		if ev == nil || ev.RoomID != room || len(ev.ID) < 2 || ev.ID[0] != '$' || seen[ev.ID] || threadRootOf(ev) != "" {
			continue
		}
		if msg := src.message(ctx, ev); msg != nil && !msg.IsPending {
			seen[ev.ID] = true
			msgs = append(msgs, msg)
		}
	}
	p.index = state.MessageIndexInSlice(msgs, resolved)
	if p.index < 0 {
		if resolved != target {
			return resolved, nil
		}
		if kind == focusEvent || len(msgs) == 0 {
			return "", errFocusTargetNotRendered
		}
		p.firstUnread = kind == focusMarker && pos < len(msgs)
		p.index = min(pos, len(msgs)-1)
	}
	p.target = msgs[p.index].EventID
	p.window = &state.FocusedTimeline{TargetEventID: p.target, Messages: msgs,
		StartToken: resp.Start, EndToken: resp.End, HistoryStart: state.HistoryMore, HistoryEnd: state.HistoryMore}
	if resp.Start == "" {
		p.window.HistoryStart = state.HistoryReached
	}
	if resp.End == "" {
		p.window.HistoryEnd = state.HistoryReached
	}
	p.summariesFor(ctx, src)
	return "", nil
}

func liveTarget(st *state.Store, room id.RoomID, target id.EventID) bool {
	if i := st.MessageIndexLocked(room, target); i >= 0 {
		msg := st.Timelines[room][i]
		return msg.RoomID == room && msg.ThreadRoot == "" && !msg.IsPending
	}
	return false
}

// Install is a synchronous Lookup.Accept callback. A server hit may have
// become live since preparation. A vanished live-only hit has no fallback.
func (p *PreparedFocus) Install() (id.EventID, bool) {
	if p == nil || p.used || p.origin.account == nil {
		return "", false
	}
	p.used = true
	room := p.origin.stream.Room
	p.origin.commit(func(st *state.Store) {
		if !p.authorized() {
			return
		}
		result := p.origin
		if liveTarget(st, room, p.target) {
			st.ClearFocusedTimelineLocked(room)
			result.stream.Focus = ""
		} else {
			ft := p.window
			if ft == nil {
				return
			}
			var hit bool
			ft.Messages, hit = spliceLiveOverlapLocked(ft.Messages, st.Timelines[room], p.index+1)
			if hit {
				ft.EndToken, ft.HistoryEnd = "", state.HistoryReached
			}
			p.cacheLocked(st)
			result.stream.Session = st.SetFocusedTimelineLocked(room, ft)
			result.stream.Focus = p.target
			p.missing = resolveSliceReplies(ft.Messages, nil, nil)
		}
		p.installed = result
	})
	if p.installed.account == nil {
		return "", false
	}
	return p.target, p.firstUnread
}

// Publish runs only after the reader has advanced to the installed stream.
func (p *historyBatch) Publish(lifetime context.Context) {
	o := p.installed
	p.installed = historyOrigin{}
	if lifetime.Err() != nil || !o.current() {
		return
	}
	o.account.service.notify()
	if len(p.missing) != 0 {
		go o.completeReplies(lifetime, p.missing, p.ignored)
	}
}

// A context lookup ends at acceptance. Remaining replies belong to the
// installed stream, not to that lookup or another focused window.
func (o historyOrigin) completeReplies(parent context.Context, missing []id.EventID, ignored *map[id.UserID]struct{}) {
	a := o.account
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	src := eventSource{service: a.service, client: a.hi, batch: newEventLRU(len(missing))}
	resolved := make(map[id.EventID]*state.ReplyRef, len(missing))
	for _, target := range missing {
		if ctx.Err() != nil || !o.current() || ignored != a.service.ignoredUsers.Load() {
			return
		}
		ev, err := a.hi.GetEvent(ctx, o.stream.Room, target)
		if err == nil && ev != nil && ev.RoomID == o.stream.Room && ev.ID == target && !a.service.isIgnoredSender(ev.Sender) {
			resolved[target] = src.reply(ctx, ev)
		}
	}
	changed := false
	o.commit(func(st *state.Store) {
		if ctx.Err() != nil || ignored != a.service.ignoredUsers.Load() {
			return
		}
		room := o.stream.Room
		switch {
		case o.stream.Focus != "":
			ft := st.FocusedTimelines[room]
			changed = applyReplyRefs(ft.Messages, resolved)
			if changed {
				ft.Rev++
			}
		case o.stream.Thread != "":
			tt := st.ThreadTimelines[room]
			changed = applyReplyRefs(tt.Messages, resolved)
			if changed {
				tt.Rev++
			}
		default:
			changed = applyReplyRefs(st.Timelines[room], resolved)
			if changed {
				st.TimelineRev[room]++
			}
		}
	})
	if changed {
		a.service.notify()
	}
}

// DismissFocus returns the notification to run after ReturnToLive finishes.
// A nil return means the exact stream could not be dismissed.
func (a *SignIn) DismissFocus(view *state.TimelineView, stream state.TimelineStream) func() {
	if a == nil || stream.Thread != "" || stream.Focus == "" {
		return nil
	}
	o := historyOrigin{a, view, stream}
	var notify func()
	o.commit(func(st *state.Store) {
		if st.ClearFocusedTimelineLocked(stream.Room) {
			o.stream.Focus = ""
			var delivered atomic.Bool
			notify = func() {
				if !delivered.Swap(true) && o.current() {
					a.service.notify()
				}
			}
		}
	})
	return notify
}
