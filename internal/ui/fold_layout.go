// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import "github.com/nsgo-dev/nsgo/core"

type foldPosture uint8

const (
	flat foldPosture = iota
	book
	tabletop
)

type foldLayout struct {
	posture       foldPosture
	first, second core.Bounds
}

// Geometry is in window coordinates. Keyboard occlusion changes only the
// height of a placed slot, never which regions or how many chats we use.
func resolveFoldLayout(size core.Size, safe core.Edges, g core.Geometry) foldLayout {
	usable := func(r core.Region) core.Bounds {
		b, s := r.Frame, r.SafeArea
		x, y := max(safe.Left, b.Origin.X+s.Left), max(safe.Top, b.Origin.Y+s.Top)
		right := min(size.Width-safe.Right, b.Origin.X+b.Size.Width-s.Right)
		bottom := min(size.Height-safe.Bottom, b.Origin.Y+b.Size.Height-s.Bottom)
		return core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: max(0, right-x), Height: max(0, bottom-y)}}
	}
	window := usable(core.Region{Frame: core.Bounds{Size: size}})
	if len(g.Regions) >= 2 {
		x, y := usable(g.Regions[0]), usable(g.Regions[1])
		if x.Origin.X+x.Size.Width <= y.Origin.X {
			return foldLayout{book, x, y}
		}
		if x.Origin.Y+x.Size.Height <= y.Origin.Y {
			return foldLayout{tabletop, x, y}
		}
	}
	// An occluding hinge need not be separating. nsgo then reserves it
	// inside one region rather than reporting two.
	var cut core.Bounds
	var horizontal bool
	if len(g.Regions) == 1 {
		r := g.Regions[0]
		if r.Frame.Size.Width > 0 && r.Frame.Size.Height > 0 {
			window = usable(r)
		}
		cut = r.Reserved
		horizontal = cut.Size.Width > cut.Size.Height
	}
	for _, o := range g.Obstructions {
		if o.Separating || o.Occluding {
			cut, horizontal = o.Frame, o.Horizontal
			break
		}
	}
	x, y := window, window
	if horizontal && cut.Size.Width > 0 {
		x.Size.Height = cut.Origin.Y - window.Origin.Y
		y.Origin.Y = cut.Origin.Y + cut.Size.Height
		y.Size.Height -= y.Origin.Y - window.Origin.Y
		if x.Size.Height > 0 && y.Size.Height > 0 {
			return foldLayout{tabletop, x, y}
		}
	} else if cut.Size.Height > 0 {
		x.Size.Width = cut.Origin.X - window.Origin.X
		y.Origin.X = cut.Origin.X + cut.Size.Width
		y.Size.Width -= y.Origin.X - window.Origin.X
		if x.Size.Width > 0 && y.Size.Width > 0 {
			return foldLayout{book, x, y}
		}
	}
	return foldLayout{first: window}
}

func (a *App) geometry() foldLayout {
	if a.WindowController == nil || a.fold == nil {
		return foldLayout{}
	}
	return a.fold.Get()
}

func (l foldLayout) fitsSplit(minimum core.Points) bool {
	switch l.posture {
	case book:
		return min(l.first.Size.Width, l.second.Size.Width) >= minimum
	case tabletop:
		return l.second.Size.Width >= 2*minimum
	default:
		return l.first.Size.Width >= 2*minimum
	}
}

func (a *App) foldedWorkspace(cx *core.Scope, list, primary, secondary, stage *core.Holder, conversation func(core.EnvEdges) core.Node) core.Node {
	return core.LayoutBuilder{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Position: core.Relative, Overflow: core.Hidden},
		Build: func(cx *core.Scope, box core.LayoutBox) core.Node {
			slot := func(bounds func(foldLayout) core.Bounds, content core.Node) core.Node {
				return core.View{StyleFunc: func() core.Style {
					b := bounds(a.geometry())
					return core.Style{
						Position: core.Absolute,
						Left:     core.Pt(b.Origin.X), Top: core.Pt(b.Origin.Y),
						Width: core.Pt(b.Size.Width), Height: core.Pt(max(0, min(b.Size.Height, box.Height()-b.Origin.Y))),
						Overflow: core.Hidden,
					}
				}, Children: []core.Node{content}}
			}
			bookSplit := func() bool { return a.geometry().posture == book && a.dualChat() }
			return core.Group{
				slot(func(l foldLayout) core.Bounds { return l.first }, core.Show{
					When: a.tabletopStage,
					Then: func(*core.Scope) core.Node { return stage.Place() },
					Else: func(*core.Scope) core.Node {
						return core.Show{
							When: func() bool { return bookSplit() && a.activePane.Get() == paneChat },
							Then: func(*core.Scope) core.Node { return primary.Place() },
							Else: func(*core.Scope) core.Node { return list.Place() },
						}
					},
				}),
				slot(func(l foldLayout) core.Bounds { return l.second }, core.Show{
					When: bookSplit,
					Then: func(*core.Scope) core.Node { return secondary.Place() },
					Else: func(*core.Scope) core.Node {
						return core.Show{
							When: func() bool { return a.tabletopStage() && a.activePane.Get() == paneRooms },
							Then: func(*core.Scope) core.Node { return list.Place() },
							Else: func(*core.Scope) core.Node { return conversation(core.EnvEdges{}) },
						}
					},
				}),
			}
		},
	}
}
