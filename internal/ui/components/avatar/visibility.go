// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package avatar binds a list cell's measured visibility to permitted media.
package avatar

import "github.com/nsgo-dev/nsgo/core"

type interval struct{ first, end int }

// Viewport belongs to one list. Its reported range is a candidate set, not
// evidence that a cell's estimated position has survived measurement.
type Viewport struct {
	Ref  core.Ref
	rows *core.Signal[interval]
}

func NewViewport(cx *core.Scope) *Viewport {
	return &Viewport{rows: core.NewSignal(cx, interval{})}
}

func (v *Viewport) Changed(items core.ViewableItems) {
	var next interval
	if n := len(items.Viewable); n > 0 {
		next = interval{items.Viewable[0].Index, items.Viewable[n-1].Index + 1}
	}
	v.rows.Set(next)
}

type Cell struct {
	Ref      core.Ref
	index    func() int
	viewport *Viewport
	frame    *core.Signal[core.Bounds]
}

func (v *Viewport) Cell(cx *core.Scope, slot core.ListRow) *Cell {
	return &Cell{index: slot.Index, viewport: v, frame: core.NewSignal(cx, core.Bounds{})}
}

func (c *Cell) Layout(b core.Bounds) { c.frame.Set(b) }

func (c *Cell) candidate() bool {
	i, r := c.index(), c.viewport.rows.Get()
	return i >= r.first && i < r.end && c.frame.Get().Size.Height > 0
}

func (c *Cell) visible() bool {
	if !c.candidate() {
		return false
	}
	b, ok := c.Ref.Bounds()
	view, mounted := c.viewport.Ref.Bounds()
	if !ok || !mounted {
		return false
	}
	return max(view.Origin.Y, b.Origin.Y) < min(view.Origin.Y+view.Size.Height, b.Origin.Y+b.Size.Height) &&
		max(view.Origin.X, b.Origin.X) < min(view.Origin.X+view.Size.Width, b.Origin.X+b.Size.Width)
}
