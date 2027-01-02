// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"slices"
	"strconv"
	"time"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/state"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// messageReactionMenuBar renders the 2x5 quick-reaction grid at the top of a
// message right-click menu (9 most recent reactions — including custom mxc://
// and freeform reactions — plus a circular "..." button that swaps the menu
// in place into the full emoji & custom reaction picker).
func (a *App) messageReactionMenuBar(
	cx *core.Scope,
	msgAt func() *state.Message,
	reactWith func(key string),
	openMore func(),
) core.Node {
	const (
		quickTileSize  = core.Points(30)
		quickEmojiEdge = core.Points(20)
	)
	keysMemo := core.NewMemoFunc(cx, a.quickReactionKeys, slices.Equal)

	emojiBtn := func(slot int) core.Node {
		keyAt := func() string {
			ks := keysMemo.Get()
			if slot < len(ks) {
				return ks[slot]
			}
			return ""
		}
		isCustom := func() bool { return isMXCReactionKey(keyAt()) }
		customImg := a.trackMedia(cx, func() mxmedia.Ref {
			k := keyAt()
			if !isMXCReactionKey(k) {
				return mxmedia.Ref{}
			}
			return mxmedia.Ref{MXC: id.ContentURIString(k), Use: mxmedia.Emoji, Size: customEmojiThumbMaxEdge}
		}, nil)
		return base.MenuItem{
			LabelFunc: func() string { return locales.ReactionReactEmoji(cx, keyAt()) },
			OnSelect: func() {
				if k := keyAt(); k != "" {
					reactWith(k)
				}
			},
			StyleFunc: func() core.Style {
				p := a.roles()
				bg := core.Transparent
				hover := p.Hover
				if k := keyAt(); k != "" && messageHasOwnReaction(msgAt(), k) {
					bg = p.AccentContainer
					hover = p.AccentContainer
				}
				return core.Style{
					Width:          core.Pt(kit.Pt(cx, quickTileSize)),
					Height:         core.Pt(kit.Pt(cx, quickTileSize)),
					CornerRadius:   kit.Pt(cx, 6),
					Overflow:       core.Hidden,
					Background:     bg,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					FlexShrink:     core.NoShrink,
					Cursor:         core.CursorPointer,
					Hover:          &core.Style{Background: hover},
				}
			},
			Children: []core.Node{
				core.Show{
					When: isCustom,
					Then: func(*core.Scope) core.Node {
						return core.View{
							Style: core.Style{
								Width:          core.Pt(kit.Pt(cx, quickEmojiEdge)),
								Height:         core.Pt(kit.Pt(cx, quickEmojiEdge)),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
							},
							Children: []core.Node{
								customImg.View(mediaViewSpec{
									Fit:    core.Contain,
									Style:  fillBox,
									Failed: a.mediaFailedIcon(kit.Pt(cx, 13)),
									Placeholder: func(*core.Scope) core.Node {
										return core.Icon{
											SVG:   lucide.Image(),
											Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextFaint},
										}
									},
								}),
							},
						}
					},
					Else: func(*core.Scope) core.Node {
						return core.Text{
							ContentFunc:   func() string { return formatReactionKeyText(keyAt()) },
							MaxLines:      1,
							EllipsizeMode: core.EllipsizeTail,
							StyleFunc: func() core.Style {
								k := formatReactionKeyText(keyAt())
								return core.Style{
									MaxWidth:   core.Pt(kit.Pt(cx, quickTileSize-4)),
									FontSize:   quickReactionFontSize(kit.Scale(cx), k),
									FontWeight: core.FontWeightMedium,
									Color:      a.roles().Text,
								}
							},
						}
					},
				},
			},
		}
	}

	row1 := make([]core.Node, 0, 5)
	for i := range 5 {
		row1 = append(row1, emojiBtn(i))
	}
	row2 := make([]core.Node, 0, 5)
	for i := 5; i < 9; i++ {
		row2 = append(row2, emojiBtn(i))
	}
	row2 = append(row2, base.MenuItem{
		LabelFunc:       func() string { return locales.ReactionMore(cx) },
		NoCloseOnSelect: true,
		OnSelect:        openMore,
		Style: core.Style{
			Width:          core.Pt(kit.Pt(cx, quickTileSize)),
			Height:         core.Pt(kit.Pt(cx, quickTileSize)),
			CornerRadius:   kit.Pt(cx, 6),
			Background:     theme.ColorFill,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
			Cursor:         core.CursorPointer,
			Hover:          &core.Style{Background: theme.ColorFillStrong},
		},
		Children: []core.Node{
			core.Icon{
				SVG: lucide.Ellipsis(),
				Style: core.Style{
					FontSize: kit.Pt(cx, 14),
					Color:    theme.ColorText,
				},
			},
		},
	})

	return core.View{
		Style: core.Style{
			Direction: core.Column,
			Padding:   kit.EdgesXY(kit.Pt(cx, 6), kit.Pt(cx, 3)),
			Gap:       kit.Pt(cx, 4),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifySpaceBetween,
					Gap:            kit.Pt(cx, 4),
				},
				Children: row1,
			},
			core.View{
				Style: core.Style{
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifySpaceBetween,
					Gap:            kit.Pt(cx, 4),
				},
				Children: row2,
			},
		},
	}
}

func (a *App) canOpenReactionPicker(m *state.Message) bool {
	return m != nil && !m.IsIgnored && m.SendError == "" && !a.isReadOnlyRoom(m.RoomID)
}

// adwMessageContextMenu renders a message right-click popover with the 2x4
// quick-reaction bar at the top and opens the full emoji & custom reaction
// picker in its own overlay when the user clicks "More reactions" ("...").
func (a *App) adwMessageContextMenu(
	cx *core.Scope,
	style core.Style,
	onOpenChange func(bool, base.Reason),
	trigger core.Node,
	msgAt func() *state.Message,
	reactWith func(key string),
	noLongPress bool,
	opener *messageMenuOpener,
	items ...core.Node,
) core.Node {
	menuOpen := core.NewSignal(cx, false)
	showPicker := core.NewSignal(cx, false)
	selectionMenu := core.NewSignal(cx, false)
	menuAnchor := core.NewSignal(cx, core.Point{})
	pickerAnchor := core.NewSignal(cx, core.Bounds{})
	consumeOutside := core.NewSignal(cx, false)

	if opener != nil {
		opener.reactionsAt = func(pt core.Point) {
			pickerAnchor.Set(core.Bounds{Origin: pt})
			showPicker.Set(true)
			if onOpenChange != nil {
				onOpenChange(true, base.ReasonContextMenu)
			}
		}
		opener.menuAt = func(pt core.Point) {
			m := msgAt()
			if m != nil && m.IsIgnored {
				return
			}
			menuAnchor.Set(pt)
			pickerAnchor.Set(core.Bounds{Origin: pt})
			selectionMenu.Set(a.hasSelectedMessages() && m != nil && a.isMessageSelected(m.EventID))
			showPicker.Set(false)
			consumeOutside.Set(true)
			menuOpen.Set(true)
			if onOpenChange != nil {
				onOpenChange(true, base.ReasonContextMenu)
			}
		}
	}

	closeMenu := func() {
		wasOpen := menuOpen.GetUntracked() || showPicker.GetUntracked()
		menuOpen.Set(false)
		showPicker.Set(false)
		consumeOutside.Set(false)
		if wasOpen && onOpenChange != nil {
			onOpenChange(false, 0)
		}
	}

	closePicker := func() {
		wasOpen := showPicker.GetUntracked()
		showPicker.Set(false)
		consumeOutside.Set(false)
		if wasOpen && !menuOpen.GetUntracked() && onOpenChange != nil {
			onOpenChange(false, 0)
		}
	}

	// Close the selection context menu if selection mode ends while it is open
	// (e.g. via Escape or the toolbar Close button), while keeping selectionMenu
	// latched so the closing transition never morphs into the normal menu.
	cx.Effect(func() {
		if !a.hasSelectedMessages() && menuOpen.GetUntracked() && selectionMenu.GetUntracked() {
			closeMenu()
		}
	})

	normalItems := make([]core.Node, 0, 1+len(items))
	normalItems = append(normalItems,
		// Built when the popup mounts, not per message row: the bar's memo,
		// media tracking, and ten tiles were most of a row's allocations.
		core.Show{
			When: func() bool {
				m := msgAt()
				return m == nil || a.canOpenReactionPicker(m)
			},
			Then: func(barCx *core.Scope) core.Node {
				return core.Group{
					a.messageReactionMenuBar(barCx, msgAt, reactWith, func() {
						showPicker.Set(true)
						menuOpen.Set(false)
					}),
					adwContextMenuSeparator(cx),
				}
			},
		},
	)
	normalItems = append(normalItems, items...)

	menuStyle := style
	if !noLongPress {
		menuStyle = core.Style{Width: core.Pct(100)}
	}

	menu := core.Group{
		base.ContextMenu{
			Open:                menuOpen.Get,
			NoLongPress:         noLongPress,
			AnchorAt:            menuAnchor.Get,
			ConsumeOutsidePress: consumeOutside.Get,
			OnPosition: func(pos core.OverlayPosition) {
				if pos.Anchor != (core.Bounds{}) {
					pickerAnchor.Set(pos.Anchor)
				}
			},
			OnOpenChange: func(open bool, r base.Reason) {
				if open {
					a.selection.cancelHold()
					m := msgAt()
					if m != nil && m.IsIgnored {
						return
					}
					selectionMenu.Set(a.hasSelectedMessages() && m != nil && a.isMessageSelected(m.EventID))
					consumeOutside.Set(r == base.ReasonLongPress)
					showPicker.Set(false)
				} else if !showPicker.GetUntracked() {
					consumeOutside.Set(false)
				}
				menuOpen.Set(open)
				if onOpenChange != nil && (open || !showPicker.GetUntracked()) {
					onOpenChange(open, r)
				}
			},
			Style:         menuStyle,
			Offset:        kit.Pt(cx, 4),
			Margin:        kit.Pt(cx, 8),
			StartingStyle: menuEnterStyle(cx, motionFromAbove),
			EndingStyle:   menuExitStyle(),
			PopupStyleFunc: func() core.Style {
				p := a.roles()
				return core.Style{
					MinWidth:     core.Pt(kit.Pt(cx, 208)),
					MaxWidth:     core.Pt(kit.Pt(cx, 280)),
					Padding:      core.All(kit.Pt(cx, 5)),
					CornerRadius: kit.Pt(cx, 10),
					Background:   p.Popover,
					BorderWidth:  1,
					BorderColor:  p.Border,
					Color:        p.Text,
					TextAlign:    core.TextAlignStart,
					FontFamily:   kit.OverlayFontFamily(cx),
					Gap:          kit.Pt(cx, 2),
					Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: p.Shadow}},
					Transition:   kit.TransitionPopover(),
				}
			},
			Trigger: trigger,
			Children: []core.Node{
				core.Show{
					When: selectionMenu.Get,
					Then: func(selCx *core.Scope) core.Node {
						return core.Group{
							adwContextMenuItemFunc(cx, lucide.Copy, func() string { return locales.MsgSelectCopyConversation(selCx) }, func() {
								closeMenu()
								a.copySelectedConversation(selCx)
							}),
							adwContextMenuItemFunc(cx, lucide.Image, func() string { return locales.MsgSelectGenerateImage(selCx) }, func() {
								closeMenu()
								a.startExportSelectedMessagesImage(selCx)
							}),
							core.Show{
								When: a.canForwardSelectedMessages,
								Then: func(fwdCx *core.Scope) core.Node {
									return adwContextMenuItemFunc(cx, lucide.Forward, func() string { return locales.MsgForward(fwdCx) }, func() {
										closeMenu()
										a.forwardSelectedMessages()
									})
								},
							},
							adwContextMenuSeparator(cx),
							adwContextMenuItemFunc(cx, lucide.X, func() string { return locales.MsgSelectCancel(selCx) }, func() {
								closeMenu()
								a.clearMessageSelection()
							}),
							core.Show{
								When: a.canDeleteSelectedMessages,
								Then: func(delCx *core.Scope) core.Node {
									return core.Group{
										adwContextMenuSeparator(cx),
										adwContextMenuDestructiveItemFunc(cx, lucide.Trash, func() string { return locales.MsgDelete(delCx) }, func() {
											closeMenu()
											a.deleteSelectedMessages(delCx)
										}),
									}
								},
							},
						}
					},
					Else: func(*core.Scope) core.Node {
						return core.Group(normalItems)
					},
				},
			},
		},
		core.Show{
			When: showPicker.Get,
			Then: func(pickerCx *core.Scope) core.Node {
				useBackdrop := core.Untracked(pickerCx, consumeOutside.Get) || core.Untracked(pickerCx, func() bool { return kit.TouchInput(pickerCx) })
				popup := core.Overlay{
					AnchorBounds:   pickerAnchor.Get,
					Placement:      core.PlaceBottom,
					Align:          core.AlignStart,
					Offset:         kit.Pt(pickerCx, 4),
					Margin:         kit.Pt(pickerCx, 8),
					HoldToRoom:     true,
					Role:           core.RoleDialog,
					TestID:         "message-reaction-picker",
					OnPressOutside: func(core.Point) { closePicker() },
					OnCancel:       closePicker,
					StyleFunc: func() core.Style {
						p := a.roles()
						return core.Style{
							Padding:      core.All(0),
							CornerRadius: kit.Pt(pickerCx, 10),
							Background:   p.Popover,
							BorderWidth:  1,
							BorderColor:  p.Border,
							TextAlign:    core.TextAlignStart,
							FontFamily:   kit.OverlayFontFamily(pickerCx),
							Overflow:     core.Hidden,
							Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(pickerCx, 6)}, Blur: kit.Pt(pickerCx, 18), Color: p.Shadow}},
						}
					},
					Children: []core.Node{
						func() core.Node {
							rw, rh := core.Points(328), core.Points(380)
							if isMobilePlatform(pickerCx) {
								rw, rh = 312, 320
								if win := core.Untracked(pickerCx, pickerCx.Env().Window); win.Width > 0 && win.Height > 0 {
									if maxW := win.Width - kit.Pt(pickerCx, 24); maxW > 0 && rw > maxW {
										rw = maxW
									}
									if maxH := core.Points(float64(win.Height) * 0.48); maxH > 0 && rh > maxH {
										rh = maxH
									}
								}
							}
							return a.emojiPickerPanel(pickerCx, emojiPickerOptions{
								RoomID: func() id.RoomID {
									if m := msgAt(); m != nil && m.RoomID != "" {
										return m.RoomID
									}
									return a.selectedRoom.Get()
								},
								Width:            rw,
								Height:           rh,
								AllowFreeform:    true,
								AllowCustomPacks: true,
								OnCancel:         closePicker,
								OnSelect: func(key string) {
									closePicker()
									reactWith(key)
								},
							})
						}(),
					},
				}
				if !useBackdrop {
					return popup
				}
				backdrop := core.Overlay{
					Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100)},
					Children: []core.Node{
						core.View{
							Style:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
							NoFocus: true,
							OnPress: func(core.PressEvent) { closePicker() },
						},
					},
				}
				return core.Group{backdrop, popup}
			},
		},
	}
	if !noLongPress {
		return a.isolateContextMenuTouchHold(cx, style, menu)
	}
	return menu
}

func (a *App) renderMessageMenuAction(cx *core.Scope, action messageMenuAction) core.Node {
	label := func() string {
		if action.Label == nil {
			return ""
		}
		return action.Label(cx)
	}
	onSelect := func() {
		if action.OnSelect != nil {
			action.OnSelect(cx)
		}
	}
	if action.Destructive {
		return adwContextMenuDestructiveItemFunc(cx, action.Icon, label, onSelect)
	}
	return adwContextMenuItemFunc(cx, action.Icon, label, onSelect)
}

func (a *App) renderMessageMenuEntry(cx *core.Scope, entry messageMenuEntry) core.Node {
	switch entry.Kind {
	case messageMenuSplit:
		primary, secondary := entry.Primary, entry.Secondary
		return core.Group{
			core.Show{
				When: func() bool { return actionVisible(primary) && actionVisible(secondary) },
				Then: func(rowCx *core.Scope) core.Node {
					return adwContextMenuSplitRow(
						rowCx,
						primary.Icon,
						func() string { return primary.Label(rowCx) },
						primary.Destructive,
						func() {
							if primary.OnSelect != nil {
								primary.OnSelect(rowCx)
							}
						},
						secondary.Icon,
						func() string { return secondary.Label(rowCx) },
						secondary.Destructive,
						func() {
							if secondary.OnSelect != nil {
								secondary.OnSelect(rowCx)
							}
						},
					)
				},
			},
			core.Show{
				When: func() bool { return actionVisible(primary) && !actionVisible(secondary) },
				Then: func(rowCx *core.Scope) core.Node { return a.renderMessageMenuAction(rowCx, primary) },
			},
			core.Show{
				When: func() bool { return !actionVisible(primary) && actionVisible(secondary) },
				Then: func(rowCx *core.Scope) core.Node { return a.renderMessageMenuAction(rowCx, secondary) },
			},
		}
	case messageMenuSubmenu:
		items := entry.Items
		visibleCount := func() int {
			n := 0
			for _, item := range items {
				if actionVisible(item) {
					n++
				}
			}
			return n
		}
		itemNodes := func() []core.Node {
			nodes := make([]core.Node, 0, len(items))
			for _, item := range items {
				act := item
				nodes = append(nodes, core.Show{
					When: func() bool { return actionVisible(act) },
					Then: func(itemCx *core.Scope) core.Node { return a.renderMessageMenuAction(itemCx, act) },
				})
			}
			return nodes
		}
		return core.Group{
			core.Show{
				When: func() bool { return visibleCount() == 1 },
				Then: func(*core.Scope) core.Node { return core.Group(itemNodes()) },
			},
			core.Show{
				When: func() bool { return visibleCount() >= 2 },
				Then: func(subCx *core.Scope) core.Node {
					return adwContextMenuSubmenuFunc(
						subCx,
						entry.Key,
						entry.Icon,
						func() string { return entry.Label(subCx) },
						itemNodes()...,
					)
				},
			},
		}
	default:
		action := entry.Action
		return core.Show{
			When: func() bool { return actionVisible(action) },
			Then: func(itemCx *core.Scope) core.Node { return a.renderMessageMenuAction(itemCx, action) },
		}
	}
}

func (a *App) renderMessageMenuSections(cx *core.Scope, sections []messageMenuSection) core.Node {
	var nodes []core.Node
	for i := range sections {
		idx := i
		if idx > 0 {
			nodes = append(nodes, core.Show{
				When: func() bool {
					if !sectionVisible(sections[idx]) {
						return false
					}
					for prev := range idx {
						if sectionVisible(sections[prev]) {
							return true
						}
					}
					return false
				},
				Then: func(*core.Scope) core.Node { return adwContextMenuSeparator(cx) },
			})
		}
		for _, entry := range sections[idx].Entries {
			nodes = append(nodes, a.renderMessageMenuEntry(cx, entry))
		}
	}
	return core.Group(nodes)
}

func (a *App) adwUnifiedMessageContextMenu(
	cx *core.Scope,
	style core.Style,
	onOpenChange func(bool, base.Reason),
	trigger core.Node,
	target messageMenuTarget,
) core.Node {
	reactWith := func(key string) { a.toggleMessageReaction(target.Message(), key) }
	return a.adwMessageContextMenu(
		cx,
		style,
		onOpenChange,
		trigger,
		target.Message,
		reactWith,
		target.NoLongPress,
		target.Opener,
		core.Func(func(menuCx *core.Scope) core.Node {
			return a.renderMessageMenuSections(menuCx, a.buildMessageMenuSections(target))
		}),
	)
}

func (a *App) adwAttachmentPaneContextMenu(
	cx *core.Scope,
	style core.Style,
	onOpenChange func(bool, base.Reason),
	trigger core.Node,
	target messageMenuTarget,
) core.Node {
	return adwContextMenu(cx,
		style,
		onOpenChange,
		trigger,
		core.Func(func(menuCx *core.Scope) core.Node {
			return a.renderMessageMenuSections(menuCx, a.buildMessageMenuSections(target))
		}),
	)
}

type saveEmojiTarget struct {
	MXC                id.ContentURIString
	LocalPath          string
	LocalCleanup       func()
	Filename           string
	SuggestedShortcode string
	IsSticker          bool
	SelectableUsage    bool
	Body               string
	Animated           *bool
	MIME               string
	Width              int
	Height             int
	Size               int64
}

func (a *App) readReactionDetails(op *scopedOp, roomID id.RoomID, eventID id.EventID, key string, then func(mxmodel.ReactionDetails)) {
	switch {
	case a.reactionDetailsFn != nil:
		then(a.reactionDetailsFn(roomID, eventID, key))
	case a.matrix != nil:
		readThen(a, op, func(ctx context.Context, svc backend.Service) mxmodel.ReactionDetails {
			return svc.GetReactionDetails(ctx, roomID, eventID, key)
		}, then)
	default:
		then(mxmodel.ReactionDetails{Key: key})
	}
}

// adwReactionPillContextMenu wraps a single reaction pill with a right-click
// anchored menu showing a bounded scrollable list of users who reacted
// (clickable to open User Details) plus reaction and MSC2545/MSC4459 pack
// actions. Anchoring to the pill keeps the menu moving with timeline scrolls
// and closes it once the pill scrolls out of sight.
func (a *App) adwReactionPillContextMenu(
	cx *core.Scope,
	trigger core.Node,
	msgAt func() *state.Message,
	reactionAt func() state.Reaction,
) core.Node {
	const (
		reactionMenuHold        = 400 * time.Millisecond
		reactionMenuSlopSquared = 10 * 10
	)
	anchor := new(core.Ref)
	open := core.NewSignal(cx, false)
	detailsSig := core.NewSignal[*mxmodel.ReactionDetails](cx, nil)
	getDetails := func() mxmodel.ReactionDetails {
		if d := detailsSig.Get(); d != nil {
			return *d
		}
		return mxmodel.ReactionDetails{}
	}

	detailsRead := newScopedOp(cx)
	openMenu := func() {
		m := msgAt()
		r := reactionAt()
		if m == nil || r.Key == "" {
			detailsSig.Set(nil)
			open.Set(true)
			return
		}
		a.readReactionDetails(detailsRead, m.RoomID, m.EventID, r.Key, func(d mxmodel.ReactionDetails) {
			detailsSig.Set(&d)
			open.Set(true)
		})
	}

	hold := kit.NewScopeTimer(cx)
	var holdAt core.Point

	items := []core.Node{
		// Bounded scrollable "Reacted by" list
		core.Show{
			When: func() bool { return len(getDetails().Senders) > 0 },
			Then: func(cx *core.Scope) core.Node {
				return core.Group{
					core.Text{
						ContentFunc: func() string {
							n := len(getDetails().Senders)
							return locales.ReactionReactedBy(cx, strconv.Itoa(n))
						},
						Style: core.Style{
							FontSize:   kit.Pt(cx, 11.5),
							FontWeight: core.FontWeightSemibold,
							Color:      theme.ColorTextMuted,
							Padding:    kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 4)),
						},
					},
					core.Scroll{
						Style: core.Style{
							MaxHeight: core.Pt(kit.Pt(cx, 180)),
							MinWidth:  core.Pt(kit.Pt(cx, 200)),
							MaxWidth:  core.Pt(kit.Pt(cx, 240)),
						},
						Children: []core.Node{
							core.Each(
								func() []mxmodel.ReactionSender { return getDetails().Senders },
								func(s mxmodel.ReactionSender) id.UserID { return s.UserID },
								func(cx *core.Scope, itemFn func() mxmodel.ReactionSender, _ func() int) core.Node {
									return core.View{
										Role:      core.RoleMenuItem,
										LabelFunc: func() string { return itemFn().DisplayName },
										OnPress: func(core.PressEvent) {
											open.Set(false)
											s := itemFn()
											if s.UserID == "" {
												return
											}
											rid := a.selectedRoom.Get()
											if m := msgAt(); m != nil && m.RoomID != "" {
												rid = m.RoomID
											}
											a.openUserDetails(cx, s.UserID, rid)
										},
										Style: core.Style{
											Direction:    core.Row,
											AlignItems:   core.AlignCenter,
											MinHeight:    core.Pt(kit.Pt(cx, 30)),
											Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 3)),
											Gap:          kit.Pt(cx, 8),
											CornerRadius: kit.Pt(cx, 7),
											Cursor:       core.CursorPointer,
											Hover:        &core.Style{Background: theme.ColorHover},
											Active:       &core.Style{Background: theme.ColorActive},
										},
										Children: []core.Node{
											core.View{
												Style: core.Style{FlexShrink: core.NoShrink},
												Children: []core.Node{
													a.adwAvatar(
														cx,
														func() id.ContentURIString { return itemFn().AvatarMXC },
														func() string { return itemFn().Abbr },
														func() int { return itemFn().ColorIndex },
														kit.Pt(cx, 20),
														kit.Pt(cx, 999),
														kit.Pt(cx, 9),
													),
												},
											},
											core.Text{
												ContentFunc: func() string { return itemFn().DisplayName },
												MaxLines:    1,
												Style: core.Style{
													FlexGrow:   1,
													FlexShrink: core.Shrink(1),
													MinWidth:   core.Pt(0),
													FontSize:   kit.Pt(cx, 13),
													Color:      theme.ColorText,
												},
											},
										},
									}
								},
							),
						},
					},
					adwContextMenuSeparator(cx),
				}
			},
		},
		// Toggle own reaction
		adwAnchoredMenuItemFunc(cx,
			open,
			lucide.FaceSlightlySmiling,
			func() string {
				if reactionAt().Reacted {
					return locales.ReactionRemove(cx)
				}
				return locales.ReactionAdd(cx)
			},
			func() {
				a.toggleMessageReaction(msgAt(), reactionAt().Key)
			},
		),
		// Custom mxc:// reaction pack actions
		core.Show{
			When: func() bool {
				r := reactionAt()
				return isMXCReactionKey(r.Key) && !getDetails().InPersonal
			},
			Then: func(*core.Scope) core.Node {
				return adwAnchoredMenuItemFunc(cx, open, lucide.Plus, func() string { return locales.ReactionSavePersonalPack(cx) }, func() {
					r := reactionAt()
					if !isMXCReactionKey(r.Key) {
						return
					}
					suggested := ""
					if d := getDetails(); d.SourcePack != nil && d.SourcePack.Shortcode != "" {
						suggested = d.SourcePack.Shortcode
					}
					a.openSaveCustomEmojiDialog(&saveEmojiTarget{
						MXC:                id.ContentURIString(r.Key),
						SuggestedShortcode: suggested,
					})
				})
			},
		},
		core.Show{
			When: func() bool {
				r := reactionAt()
				d := getDetails()
				return isMXCReactionKey(r.Key) && d.SourcePack != nil && d.SourcePack.RoomID != "" && !d.Subscribed
			},
			Then: func(*core.Scope) core.Node {
				return adwAnchoredMenuItemFunc(cx, open, lucide.Layers, func() string { return locales.ReactionAddPack(cx) }, func() {
					d := getDetails()
					if d.SourcePack == nil || d.SourcePack.RoomID == "" || a.matrix == nil {
						return
					}
					ref := *d.SourcePack
					a.showToast(locales.ReactionAddingPack(cx))
					svc := a.matrix
					go func() {
						err := svc.SubscribeToRoomPack(context.Background(), ref)
						cx.Post(func() {
							if err != nil {
								a.showErrorToast(err, locales.ReactionAddPackFailed(cx, format.MatrixError(locales.For(cx), err)))
								return
							}
							a.showToast(locales.ReactionAddedPack(cx))
						})
					}()
				})
			},
		},
		core.Show{
			When: func() bool {
				r := reactionAt()
				d := getDetails()
				return isMXCReactionKey(r.Key) && d.SourcePack != nil && d.SourcePack.RoomID != ""
			},
			Then: func(*core.Scope) core.Node {
				return adwAnchoredMenuItemFunc(cx, open, lucide.ArrowUpRight, func() string { return locales.ReactionOpenPackRoom(cx) }, func() {
					a.openPackRoom(cx, getDetails().SourcePack)
				})
			},
		},
		adwContextMenuSeparator(cx),
		adwAnchoredMenuItemFunc(cx,
			open,
			lucide.Copy,
			func() string {
				if isMXCReactionKey(reactionAt().Key) {
					return locales.ReactionCopyImageURL(cx)
				}
				return locales.ReactionCopyEmoji(cx)
			},
			func() {
				if k := reactionAt().Key; k != "" {
					cx.SetClipboard(k)
					if isMXCReactionKey(k) {
						a.showToast(locales.ReactionCopiedImageURL(cx))
					} else {
						a.showToast(locales.ReactionCopied(cx))
					}
				}
			},
		),
	}

	return core.Group{
		core.View{
			Ref: anchor,
			Style: core.Style{
				MinWidth:   core.Pt(0),
				MaxWidth:   core.Pct(100),
				FlexShrink: core.Shrink(1),
			},
			OnContextMenu: func(core.ContextMenuEvent) { openMenu() },
			OnTouch: func(e core.TouchEvent) {
				a.stopSelectionTouchHold(e)
				if len(e.Touches) == 0 {
					hold.Cancel()
					return
				}
				isTouch := e.Touches[0].Pointer == core.PointerTouch || core.Untracked(cx, func() bool { return kit.TouchInput(cx) })
				if !isTouch {
					hold.Cancel()
					return
				}
				at := e.Touches[0].PagePosition
				switch e.Phase {
				case core.TouchStart:
					hold.Cancel()
					if len(e.Touches) != 1 {
						return
					}
					holdAt = at
					hold.After(reactionMenuHold, func() {
						cx.ClearTextSelection()
						anchor.CancelPress()
						openMenu()
					})
				case core.TouchMove:
					if dx, dy := at.X-holdAt.X, at.Y-holdAt.Y; dx*dx+dy*dy > kit.Pt(cx, reactionMenuSlopSquared) {
						hold.Cancel()
					}
				default:
					hold.Cancel()
				}
			},
			Children: []core.Node{trigger},
		},
		core.Show{
			When: open.Get,
			Then: func(popCx *core.Scope) core.Node {
				popup := core.Overlay{
					Anchor:        anchor,
					AnchorContent: true,
					Placement:     core.PlaceTop,
					Align:         core.AlignStart,
					Offset:        kit.Pt(popCx, 4),
					Margin:        kit.Pt(popCx, 8),
					HoldToRoom:    true,
					Role:          core.RoleMenu,
					OnPosition: func(p core.OverlayPosition) {
						if p.AnchorHidden {
							open.Set(false)
						}
					},
					OnPressOutside: func(core.Point) { open.Set(false) },
					OnCancel:       func() { open.Set(false) },
					StyleFunc:      func() core.Style { return adwMenuPopupStyle(cx) },
					Children:       items,
				}
				if !core.Untracked(popCx, func() bool { return kit.TouchInput(popCx) }) {
					return popup
				}
				backdrop := core.Overlay{
					Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0)},
					Children: []core.Node{
						core.View{
							Style:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
							NoFocus: true,
							OnPress: func(core.PressEvent) { open.Set(false) },
						},
					},
				}
				return core.Group{backdrop, popup}
			},
		},
	}
}
