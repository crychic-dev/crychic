// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package avatar

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"
)

type delayed struct {
	seen              []Request
	started           chan context.Context
	release, returned chan struct{}
	hit               *Picture
}

func (c *delayed) Peek(r Request) *Picture {
	c.seen = append(c.seen, r)
	if r.URI == "mxc://test/old" {
		return nil
	}
	return c.hit
}

func (c *delayed) Fetch(ctx context.Context, _ Request) *Picture {
	c.started <- ctx
	<-c.release
	close(c.returned)
	return &Picture{Pixels: image.NewRGBA(image.Rect(0, 0, 8, 8))}
}

func TestPictureCancelledOnNewOwner(t *testing.T) {
	cache := &delayed{started: make(chan context.Context, 1), release: make(chan struct{}), returned: make(chan struct{}), hit: &Picture{Pixels: image.NewRGBA(image.Rect(0, 0, 4, 4))}}
	var selected *core.Signal[id.ContentURIString]
	var current func() *Picture
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		selected = core.NewSignal[id.ContentURIString](cx, "mxc://test/old")
		v := NewViewport(cx)
		return core.List{Style: core.Style{Width: core.Pt(100), Height: core.Pt(100)}, Count: func() int { return 1 }, Key: func(int) any { return 1 }, EstimatedSize: 40,
			Ref: &v.Ref, OnViewableItemsChange: v.Changed, Row: func(cx *core.Scope, slot core.ListRow) core.Node {
				cell := v.Cell(cx, slot)
				p := Portrait{Cache: cache, Edge: 30, Cell: cell, URI: selected.Get}
				current = p.observe(cx)
				return core.View{Ref: &cell.Ref, OnLayout: cell.Layout, Style: core.Style{Height: core.Pt(40)}}
			}}
	}, nsgotest.Environment(core.Environment{PixelRatio: 1.25}))
	var first context.Context
	select {
	case first = <-cache.started:
	case <-time.After(time.Second):
		close(cache.release)
		t.Fatal("never requested")
	}
	ui.Post(func() { selected.Set("mxc://test/next") })
	ui.Settle()
	close(cache.release)
	select {
	case <-cache.returned:
	case <-time.After(time.Second):
		t.Fatal("worker stuck")
	}
	ui.Settle()
	if first.Err() == nil || current() != cache.hit || len(cache.seen) != 2 || cache.seen[1].Pixels != 38 {
		t.Fatal("late picture, wrong rounding or uncancelled effect", cache.seen)
	}
	ui.SetEnvironment(core.Environment{PixelRatio: 2})
	ui.Settle()
	if len(cache.seen) != 3 || cache.seen[2].Pixels != 60 {
		t.Fatal("stale density", cache.seen)
	}
	ui.Post(func() { selected.Set("") })
	ui.Settle()
	if current() != nil || len(cache.seen) != 3 {
		t.Fatal("revocation retained pixels or queried cache")
	}
}
