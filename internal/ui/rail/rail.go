// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rail

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/dragdrop"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/mobile"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/assets"
	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// Host is what the rail needs from the window.
type Host struct {
	// Spaces and Invites subscribe the caller. Home and direct chats come first.
	Spaces         func() []state.Space
	Invites        func() []state.Invite
	Selected       *core.Signal[id.RoomID]
	SelectedInvite *core.Signal[id.RoomID]
	Select         func(spaceID id.RoomID)
	SelectInvite   func(roomID id.RoomID)
	// Reorder calls done once the space is at index to, or could not move.
	Reorder func(spaceID id.RoomID, to int, done func())

	CanCreate    func() bool
	Create       func()
	Join         func()
	OpenDetails  func(cx *core.Scope, spaceID id.RoomID)
	Report       func(spaceID id.RoomID)
	ReadBusy     func(spaceID id.RoomID) bool
	MarkReadMenu func(cx *core.Scope, spaceID id.RoomID, separator bool) core.Node
	DisplayName  func(cx *core.Scope, space state.Space) string
	InviteAvatar func(invite state.Invite) id.ContentURIString
	Avatar       func(cx *core.Scope, mxc func() id.ContentURIString, abbr func() string, colorIdx func() int, size, radius, fontSize core.Points) core.Node
	Toast        func(text string)
}

func (host Host) View(cx *core.Scope) core.Node {
	spaces := core.NewMemoFunc(cx, host.Spaces, slices.Equal)
	spaceInvites := core.NewMemoFunc(cx, host.Invites, slices.Equal)
	virtualSpacesFn := func() []state.Space {
		sp := spaces.Get()
		if len(sp) > 2 {
			return sp[:2]
		}
		return sp
	}
	drag := &spaceRailDrag{
		host: host,
		cx:   cx,
		spaces: func() []state.Space {
			sp := spaces.Get()
			if len(sp) > 2 {
				return sp[2:]
			}
			return nil
		},
		order: core.NewSignalFunc(cx, nil, func(x, y []id.RoomID) bool {
			return (x == nil) == (y == nil) && slices.Equal(x, y)
		}),
		dragging: core.NewSignal[id.RoomID](cx, ""),
	}
	matrixSpacesFn := drag.shown
	railRef := new(core.Ref)
	prevSpace := core.Untracked(cx, host.Selected.Get)
	cx.Effect(func() {
		cur := host.Selected.Get()
		cx.Untrack(func() {
			if cur == prevSpace {
				return
			}
			prevSpace = cur
			if drag.dragging.GetUntracked() != "" || cx.Env().ReduceMotion() {
				return
			}
			railRef.AnimateLayout(kit.MotionIndicatorLayoutAnim())
		})
	})

	return dragdrop.Area{
		Children: []core.Node{core.View{
			StyleFunc: func() core.Style {
				return core.Style{
					Width:       core.Pt(core.Insets(cx).Left + kit.Pt(cx, kit.SpaceRailWidth)),
					Height:      core.Pct(100),
					Padding:     core.Edges{Top: cx.Env().TitleBar().Top},
					PaddingEnv:  core.EnvEdges{Top: core.EnvSafeArea, Left: core.EnvSafeArea},
					Background:  theme.ColorRail,
					Borders:     core.Edges{Right: 1},
					BorderColor: theme.ColorHairline,
				}
			},
			Children: []core.Node{core.Scroll{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
				core.View{
					Ref: railRef,
					Style: core.Style{
						Padding:    kit.EdgesXY(0, kit.Pt(cx, 10)),
						Gap:        kit.Pt(cx, 8),
						AlignItems: core.AlignCenter,
					},
					Children: []core.Node{
						core.Each(virtualSpacesFn, func(sp state.Space) id.RoomID { return sp.ID }, func(cx *core.Scope, item func() state.Space, _ func() int) core.Node {
							return host.virtualSpaceRailButton(cx, item)
						}),
						// Subtle divider after Home + DMs when spaces or space invites follow
						core.Show{
							When: func() bool { return len(spaceInvites.Get()) > 0 || len(matrixSpacesFn()) > 0 },
							Then: func(cx *core.Scope) core.Node {
								return core.View{
									Style: core.Style{
										Width:      core.Pt(kit.Pt(cx, 24)),
										Height:     core.Pt(1),
										Background: theme.ColorBorder,
										Margin:     kit.EdgesXY(0, kit.Pt(cx, 2)),
									},
								}
							},
						},
						core.Each(spaceInvites.Get, func(inv state.Invite) id.RoomID { return inv.RoomID }, func(cx *core.Scope, item func() state.Invite, _ func() int) core.Node {
							return host.spaceInviteRailButton(cx, item)
						}),
						core.Show{
							When: func() bool { return len(matrixSpacesFn()) > 0 },
							Then: drag.list,
						},
						host.spaceRailActionButtons(cx),
					},
				},
			}}},
		}}}
}

// spaceRailActionButtons places direct Create Space and Join Room or Space
// buttons at the bottom of the space rail.
func (host Host) spaceRailActionButtons(cx *core.Scope) core.Node {
	railBtn := func(testID string, svg func() *core.SVG, label func() string, onPress func()) core.Node {
		return core.View{
			TestID:    testID,
			Role:      core.RoleButton,
			LabelFunc: label,
			Tooltip:   kit.Tooltip(label),
			OnPress:   func(core.PressEvent) { onPress() },
			Style: core.Style{
				Width:          core.Pt(kit.Pt(cx, 40)),
				Height:         core.Pt(kit.Pt(cx, 40)),
				CornerRadius:   kit.Pt(cx, 10),
				Background:     core.Transparent,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         core.CursorPointer,
				Hover:          &core.Style{Background: theme.ColorHover},
				Active:         &core.Style{Background: theme.ColorActive},
				Transition:     kit.TransitionBg(),
			},
			Children: []core.Node{
				core.Icon{
					SVG:   svg(),
					Style: core.Style{FontSize: kit.Pt(cx, 18), Color: theme.ColorTextMuted},
				},
			},
		}
	}

	return core.Group{
		core.Show{
			When: host.CanCreate,
			Then: func(cx *core.Scope) core.Node {
				return railBtn(
					"space-rail-create",
					lucide.FolderPlus,
					func() string { return locales.CreateSpaceTitle(cx) },
					host.Create,
				)
			},
		},
		railBtn(
			"space-rail-join",
			lucide.Compass,
			func() string { return locales.SpaceRailJoin(cx) },
			host.Join,
		),
	}
}

func spaceRailItemStyle(cx *core.Scope) core.Style {
	return core.Style{
		Width:          core.Pt(kit.Pt(cx, kit.SpaceRailWidth)),
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Position:       core.Relative,
	}
}

// virtualSpaceRailButton wraps Home or DMs with its rail menu.
func (host Host) virtualSpaceRailButton(cx *core.Scope, item func() state.Space) core.Node {
	sid := core.Untracked(cx, func() id.RoomID { return item().ID })
	return kit.ContextMenu(cx,
		core.Style{},
		nil,
		host.spaceRailButton(cx, item),
		host.MarkReadMenu(cx, sid, false),
	)
}

func (host Host) spaceRailButton(cx *core.Scope, item func() state.Space) core.Node {
	isSelected := func() bool { return host.Selected.Get() == item().ID }

	// Read the stable space kind once when mounting this rail button so switching
	// spaces or receiving sync updates never tears down the button's icon/avatar.
	kind := core.Untracked(cx, func() state.SpaceKind { return item().Kind })
	var contentNode core.Node
	switch kind {
	case state.SpaceHome:
		contentNode = core.Icon{
			SVGFunc: func() *core.SVG {
				if isSelected() {
					return assets.HouseSolid()
				}
				return lucide.House()
			},
			StyleFunc: func() core.Style {
				p := kit.Roles(cx)
				c := p.TextMuted
				if isSelected() {
					c = p.OnTonal
				}
				return core.Style{FontSize: kit.Pt(cx, 19), Color: c}
			},
		}
	case state.SpaceDMs:
		contentNode = core.Icon{
			SVGFunc: func() *core.SVG {
				if isSelected() {
					return assets.UsersSolid()
				}
				return lucide.Users()
			},
			StyleFunc: func() core.Style {
				p := kit.Roles(cx)
				c := p.TextMuted
				if isSelected() {
					c = p.OnTonal
				}
				return core.Style{FontSize: kit.Pt(cx, 18), Color: c}
			},
		}
	default:
		contentNode = host.Avatar(
			cx,
			func() id.ContentURIString { return item().AvatarMXC },
			func() string { return item().Abbr },
			func() int { return item().ColorIndex },
			kit.Pt(cx, 40), kit.Pt(cx, 10), kit.Pt(cx, 14),
		)
	}

	btn := core.View{
		Style: spaceRailItemStyle(cx),
		Children: []core.Node{
			// Left edge active pill indicator
			core.Show{
				When: isSelected,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						TestID:  "space-rail-active-indicator",
						MatchID: "space-rail-active",
						Style: core.Style{
							Position:     core.Absolute,
							Left:         core.Pt(0),
							Width:        core.Pt(kit.Pt(cx, 3)),
							Height:       core.Pt(kit.Pt(cx, 22)),
							CornerRadius: kit.Pt(cx, 3),
							Background:   theme.ColorAccent,
						},
					}
				},
			},
			core.View{
				LabelFunc: func() string { return host.DisplayName(cx, item()) },
				Tooltip:   kit.Tooltip(func() string { return host.DisplayName(cx, item()) }),
				OnPress:   func(core.PressEvent) { host.Select(item().ID) },
				StyleFunc: func() core.Style {
					st := core.Style{
						Width:          core.Pt(kit.Pt(cx, 40)),
						Height:         core.Pt(kit.Pt(cx, 40)),
						CornerRadius:   kit.Pt(cx, 10),
						Background:     core.Transparent,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
						Position:       core.Relative,
						Cursor:         core.CursorPointer,
						Transition:     kit.TransitionBgOpacity(),
					}
					if kind == state.SpaceMatrix {
						if !isSelected() {
							st.Hover = &core.Style{Opacity: core.Alpha(0.9)}
						}
					} else if isSelected() {
						st.Background = theme.ColorTonal
					} else {
						st.Background = theme.ColorHover
						st.Hover = &core.Style{Background: theme.ColorActive}
						st.Active = &core.Style{Background: theme.ColorActive}
					}
					return st
				},
				Children: []core.Node{
					contentNode,
					// Unread dot
					core.Show{
						When: func() bool { return item().HasUnread && !isSelected() && !host.ReadBusy(item().ID) },
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									Position:     core.Absolute,
									Right:        core.Pt(kit.Pt(cx, -2)),
									Bottom:       core.Pt(kit.Pt(cx, -2)),
									Width:        core.Pt(kit.Pt(cx, 10)),
									Height:       core.Pt(kit.Pt(cx, 10)),
									CornerRadius: kit.Pt(cx, 999),
									Background:   theme.ColorAccent,
									BorderWidth:  kit.Pt(cx, 2),
									BorderColor:  theme.ColorRail,
								},
							}
						},
					},
					// Mark as Read progress takes the unread dot's place.
					core.Show{
						When: func() bool { return host.ReadBusy(item().ID) },
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								TestID: "space-read-progress",
								Style: core.Style{
									Position:       core.Absolute,
									Right:          core.Pt(kit.Pt(cx, -3)),
									Bottom:         core.Pt(kit.Pt(cx, -3)),
									Width:          core.Pt(kit.Pt(cx, 16)),
									Height:         core.Pt(kit.Pt(cx, 16)),
									CornerRadius:   kit.Pt(cx, 999),
									Background:     theme.ColorRail,
									AlignItems:     core.AlignCenter,
									JustifyContent: core.JustifyCenter,
								},
								Children: []core.Node{
									nsui.Spinner{Size: kit.Pt(cx, 12), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return kit.Roles(cx).Accent }},
								},
							}
						},
					},
				},
			},
		},
	}
	return btn
}

// spaceRailDrag reorders the rail's Matrix spaces by drag or menu. order is
// the order the rail shows while a drag runs or a move is being saved, and
// nil otherwise.
type spaceRailDrag struct {
	host     Host
	cx       *core.Scope
	spaces   func() []state.Space
	order    *core.Signal[[]id.RoomID]
	dragging *core.Signal[id.RoomID]
	// before is order as the drag started, which a cancel puts back.
	before []id.RoomID
	from   int
	saving int
}

// railSpaceData is a dragged space, typed so no other target takes it.
type railSpaceData id.RoomID

func (r *spaceRailDrag) shown() []state.Space {
	sp := r.spaces()
	order := r.order.Get()
	if order == nil {
		return sp
	}
	rank := make(map[id.RoomID]int, len(order))
	for i, sid := range order {
		rank[sid] = i
	}
	// Spaces joined mid-drag go last; ones that left drop out.
	out := slices.Clone(sp)
	slices.SortStableFunc(out, func(x, y state.Space) int {
		rx, okx := rank[x.ID]
		ry, oky := rank[y.ID]
		switch {
		case okx && oky:
			return cmp.Compare(rx, ry)
		case okx:
			return -1
		case oky:
			return 1
		}
		return 0
	})
	return out
}

func (r *spaceRailDrag) shownIDs() []id.RoomID {
	var ids []id.RoomID
	for _, sp := range core.Untracked(r.cx, r.shown) {
		ids = append(ids, sp.ID)
	}
	return ids
}

func (r *spaceRailDrag) start(sid id.RoomID) {
	r.before = r.order.GetUntracked()
	ids := r.shownIDs()
	r.from = slices.Index(ids, sid)
	r.order.Set(ids)
	r.dragging.Set(sid)
}

// enter puts the dragged space in to's place, so the rail shows where a
// drop lands.
func (r *spaceRailDrag) enter(to id.RoomID) {
	sid := r.dragging.GetUntracked()
	if sid == "" || sid == to {
		return
	}
	order := slices.Clone(r.order.GetUntracked())
	from, at := slices.Index(order, sid), slices.Index(order, to)
	if from < 0 || at < 0 || from == at {
		return
	}
	order = slices.Insert(slices.Delete(order, from, from+1), at, sid)
	r.order.Set(order)
	mobile.PlayHaptic(r.cx, mobile.HapticSelection)
}

func (r *spaceRailDrag) drop() {
	sid := r.dragging.GetUntracked()
	if sid == "" {
		return
	}
	to := slices.Index(r.order.GetUntracked(), sid)
	r.dragging.Set("")
	if to < 0 || to == r.from {
		r.restore()
		return
	}
	r.save(sid, to)
}

// end follows every drag; after a drop there is nothing left to undo.
func (r *spaceRailDrag) end() {
	if r.dragging.GetUntracked() == "" {
		return
	}
	r.dragging.Set("")
	r.restore()
}

func (r *spaceRailDrag) restore() {
	r.order.Set(r.before)
	r.before = nil
	r.settle()
}

// move is the menu's reorder, shown at once like a drop.
func (r *spaceRailDrag) move(sid id.RoomID, by int) {
	order := r.shownIDs()
	from := slices.Index(order, sid)
	to := from + by
	if from < 0 || to < 0 || to >= len(order) {
		return
	}
	order = slices.Insert(slices.Delete(order, from, from+1), to, sid)
	r.order.Set(order)
	r.save(sid, to)
}

// save keeps the shown order until the move settles, so the rail does not
// flash back before the store has the new orders.
func (r *spaceRailDrag) save(sid id.RoomID, to int) {
	r.saving++
	r.host.Reorder(sid, to, func() {
		r.saving--
		r.settle()
	})
}

func (r *spaceRailDrag) settle() {
	if r.saving == 0 && r.dragging.GetUntracked() == "" {
		r.order.Set(nil)
	}
}

func (r *spaceRailDrag) accept(data any) bool {
	_, ok := data.(railSpaceData)
	return ok
}

// list is the rail's Matrix spaces. Its own target takes drops that land in
// the gaps between them.
func (r *spaceRailDrag) list(cx *core.Scope) core.Node {
	return dragdrop.Target{
		View: core.View{
			Style: core.Style{Gap: kit.Pt(cx, 8), AlignItems: core.AlignCenter},
			Children: []core.Node{
				core.Each(r.shown, func(sp state.Space) id.RoomID { return sp.ID }, func(cx *core.Scope, item func() state.Space, index func() int) core.Node {
					return r.button(cx, item, index)
				}),
			},
		},
		Accept: r.accept,
		OnDrop: func(dragdrop.Event) { r.drop() },
	}
}

func (r *spaceRailDrag) button(cx *core.Scope, item func() state.Space, index func() int) core.Node {
	host := r.host
	sid := core.Untracked(cx, func() id.RoomID { return item().ID })
	menuOpen := core.NewSignal(cx, false)
	menu := kit.ContextMenu(cx,
		core.Style{},
		func(open bool, _ base.Reason) { menuOpen.Set(open) },
		host.spaceRailButton(cx, item),
		host.MarkReadMenu(cx, sid, true),
		kit.MenuItem(cx, lucide.Info, func() string { return locales.SpaceDetails(cx) }, func() {
			host.OpenDetails(cx, sid)
		}),
		kit.MenuItem(cx, lucide.Copy, func() string { return locales.SpaceCopyID(cx) }, func() {
			cx.SetClipboard(string(sid))
			host.Toast(locales.SpaceCopiedID(cx))
		}),
		kit.MenuItem(cx, lucide.Flag, func() string { return locales.ReportSpace(cx) }, func() {
			host.Report(sid)
		}),
		core.Show{
			When: func() bool { return len(r.shown()) > 1 },
			Then: func(cx *core.Scope) core.Node {
				return core.Group{
					kit.MenuSeparator(cx),
					core.Show{
						When: func() bool { return index() > 0 },
						Then: func(cx *core.Scope) core.Node {
							return kit.MenuItem(cx, lucide.ArrowUp, func() string { return locales.SpaceMoveUp(cx) }, func() { r.move(sid, -1) })
						},
					},
					core.Show{
						When: func() bool { return index() < len(r.shown())-1 },
						Then: func(cx *core.Scope) core.Node {
							return kit.MenuItem(cx, lucide.ArrowDown, func() string { return locales.SpaceMoveDown(cx) }, func() { r.move(sid, 1) })
						},
					},
				}
			},
		},
	)
	menu.Open = menuOpen.Get
	return dragdrop.Target{
		View: core.View{Children: []core.Node{
			dragdrop.Source{
				Activation: kit.DragActivation(cx),
				View: core.View{
					DelayLongPress: kit.TouchDragHoldDelay,
					StyleFunc: func() core.Style {
						if r.dragging.Get() == sid {
							return core.Style{Opacity: core.Alpha(0.35)}
						}
						return core.Style{}
					},
					// While a drag runs, the spaces it passes over show no hover.
					Children: []core.Node{core.View{
						StyleFunc: func() core.Style {
							if r.dragging.Get() != "" {
								return core.Style{PointerEvents: core.PointerEventsNone}
							}
							return core.Style{}
						},
						Children: []core.Node{menu},
					}},
				},
				Data:    func() any { return railSpaceData(sid) },
				Preview: func(any) core.Node { return host.spaceRailDragPreview(cx, item) },
				OnStart: func(any) {
					menuOpen.Set(false)
					r.start(sid)
				},
				OnEnd: func(dragdrop.Result) { r.end() },
			},
		}},
		Accept:  r.accept,
		OnEnter: func(dragdrop.Event) { r.enter(sid) },
		OnDrop:  func(dragdrop.Event) { r.drop() },
	}
}

// spaceRailDragPreview is the space's avatar following the pointer in a drag.
func (host Host) spaceRailDragPreview(cx *core.Scope, item func() state.Space) core.Node {
	return core.View{
		TestID: "space-rail-drag-preview",
		Style: core.Style{
			Width:        core.Pt(kit.Pt(cx, 40)),
			Height:       core.Pt(kit.Pt(cx, 40)),
			CornerRadius: kit.Pt(cx, 10),
		},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			return host.Avatar(
				cx,
				func() id.ContentURIString { return item().AvatarMXC },
				func() string { return item().Abbr },
				func() int { return item().ColorIndex },
				kit.Pt(cx, 40), kit.Pt(cx, 10), kit.Pt(cx, 14),
			)
		})},
	}
}

func (host Host) spaceInviteRailButton(cx *core.Scope, item func() state.Invite) core.Node {
	isSelected := func() bool { return host.SelectedInvite.Get() == item().RoomID }

	return core.View{
		Style: spaceRailItemStyle(cx),
		Children: []core.Node{
			core.Show{
				When: isSelected,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Position:     core.Absolute,
							Left:         core.Pt(0),
							Width:        core.Pt(kit.Pt(cx, 3)),
							Height:       core.Pt(kit.Pt(cx, 22)),
							CornerRadius: kit.Pt(cx, 3),
							Background:   theme.ColorAccent,
						},
					}
				},
			},
			core.View{
				LabelFunc: func() string { return locales.SpaceInviteLabel(cx, item().Name) },
				Tooltip:   kit.Tooltip(func() string { return locales.SpaceInviteTooltip(cx, item().Name) }),
				OnPress:   func(core.PressEvent) { host.SelectInvite(item().RoomID) },
				StyleFunc: func() core.Style {
					st := core.Style{
						Width:          core.Pt(kit.Pt(cx, 40)),
						Height:         core.Pt(kit.Pt(cx, 40)),
						CornerRadius:   kit.Pt(cx, 10),
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
						Position:       core.Relative,
					}
					if !isSelected() {
						st.Hover = &core.Style{Opacity: core.Alpha(0.9)}
					}
					return st
				},
				Children: []core.Node{
					host.Avatar(
						cx,
						func() id.ContentURIString { return host.InviteAvatar(item()) },
						func() string { return item().Abbr },
						func() int { return item().ColorIndex },
						kit.Pt(cx, 40), kit.Pt(cx, 10), kit.Pt(cx, 14),
					),
					core.Show{
						When: func() bool { return !isSelected() },
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									Position:     core.Absolute,
									Right:        core.Pt(kit.Pt(cx, -2)),
									Bottom:       core.Pt(kit.Pt(cx, -2)),
									Width:        core.Pt(kit.Pt(cx, 10)),
									Height:       core.Pt(kit.Pt(cx, 10)),
									CornerRadius: kit.Pt(cx, 999),
									Background:   theme.ColorAccent,
									BorderWidth:  kit.Pt(cx, 2),
									BorderColor:  theme.ColorRail,
								},
							}
						},
					},
				},
			},
		},
	}
}
