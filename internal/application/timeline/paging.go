// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package timeline

import (
	"context"
	"errors"

	"pingwink/internal/state"
)

type Direction uint8

const (
	Older Direction = iota
	Newer
)

type pageState struct {
	active *Page
	failed bool
}

// Page is a single request; only its immutable inputs may be read off the owner queue.
type Page struct {
	reader    *Reader
	stream    state.TimelineStream
	direction Direction
	ctx       context.Context
	cancel    context.CancelFunc
}

func (p *Page) View() *state.TimelineView    { return p.reader.View() }
func (p *Page) Context() context.Context     { return p.ctx }
func (p *Page) Stream() state.TimelineStream { return p.stream }
func (p *Page) Direction() Direction         { return p.direction }

func (r *Reader) resetPages() {
	for i, state := range r.pages {
		if state.active != nil {
			state.active.cancel()
		}
		r.pages[i] = pageState{}
	}
}

func (r *Reader) PageFailed(d Direction) bool {
	return d <= Newer && r.Snapshot() != nil && r.pages[d].failed
}

func (r *Reader) BeginPage(d Direction, retry bool) *Page {
	s := r.Snapshot()
	if s == nil || d > Newer {
		return nil
	}
	lane := &r.pages[d]
	if lane.active != nil || lane.failed != retry {
		return nil
	}
	now := r.view.Snapshot(s)
	if now == nil || now.Stream != s.Stream {
		return nil
	}
	if d == Older && (!now.Older || now.LoadingOlder) || d == Newer && (!now.Newer || now.LoadingNewer) {
		return nil
	}
	ctx, cancel := context.WithCancel(r.ctx)
	ticket := &Page{reader: r, stream: s.Stream, direction: d, ctx: ctx, cancel: cancel}
	*lane = pageState{active: ticket}
	return ticket
}

// Accept commits a detached result only while this exact lane is active.
// The callback must not notify observers or perform transport work.
func (p *Page) Accept(install func() bool) bool {
	r := p.reader
	if r.pages[p.direction].active != p || p.ctx.Err() != nil || !r.view.Current(p.stream) {
		return false
	}
	if !install() {
		p.Finish(context.Canceled)
		return false
	}
	return p.Finish(nil)
}

func (p *Page) Finish(err error) bool {
	r := p.reader
	lane := &r.pages[p.direction]
	if lane.active != p || p.ctx.Err() != nil {
		return false
	}
	p.cancel()
	*lane = pageState{}
	if !r.view.Current(p.stream) {
		return false
	}
	lane.failed = err != nil && !errors.Is(err, context.Canceled)
	return true
}
