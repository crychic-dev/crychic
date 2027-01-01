// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/matrix"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
)

func (a *App) messageRowContextMenu(
	cx *core.Scope, row *messageRowContent, trigger core.Node,
	selectedText *core.LinkedSignal[string], selectionBounds *core.LinkedSignal[core.Bounds],
	selectionTranslation *core.Signal[*selectedTextTranslation], contextMenuOpen *core.Signal[bool], opener *messageMenuOpener,
) core.Node {
	msgAt := row.message
	stickerDetailsSig := core.NewSignal[*matrix.ReactionDetails](cx, nil)
	getStickerDetails := func() matrix.ReactionDetails {
		if d := stickerDetailsSig.Get(); d != nil {
			return *d
		}
		return matrix.ReactionDetails{}
	}
	refreshStickerDetails := func() {
		m := msgAt()
		if m == nil || !m.IsSticker || m.MediaMXC == "" {
			stickerDetailsSig.Set(nil)
			return
		}
		if a.reactionDetailsFn != nil {
			d := a.reactionDetailsFn(m.RoomID, m.EventID, string(m.MediaMXC))
			stickerDetailsSig.Set(&d)
			return
		}
		if a.matrix != nil {
			d := a.matrix.GetStickerEventDetails(context.Background(), m.RoomID, m.EventID, m.MediaMXC)
			stickerDetailsSig.Set(&d)
		}
	}

	// Moving into the menu leaves the link. Clicking an item clears the
	// text selection before OnSelect, so snapshot both when the menu opens.
	menuLink := core.NewSignal(cx, "")
	menuSelection := core.NewSignal(cx, "")
	// shortcut: selected-text popups keep the bounds captured at menu open and do not follow scrolling.
	menuSelectionBounds := core.NewSignal(cx, core.Bounds{})

	return a.adwUnifiedMessageContextMenu(
		cx,
		core.Style{Width: core.Pct(100)},
		func(open bool, _ base.Reason) {
			contextMenuOpen.Set(open)
			if open {
				menuSelection.Set(selectedText.Get())
				menuSelectionBounds.Set(selectionBounds.Get())
				menuLink.Set(row.hoveredLink.Get())
				refreshStickerDetails()
			}
		},
		trigger,
		messageMenuTarget{
			Kind:     messageMenuAuto,
			Message:  msgAt,
			InThread: row.inThread,
			SelectedText: func() string {
				if sel := menuSelection.Get(); sel != "" {
					return sel
				}
				return selectedText.Get()
			},
			OnTranslateSelected: func(menuCx *core.Scope, text string) {
				a.translateSelectedText(cx, msgAt(), text, menuSelectionBounds.Get(), selectionTranslation)
			},
			HoveredLink:       menuLink.Get,
			ActiveReplacement: row.activeReplacement,
			StickerDetails:    getStickerDetails,
			NoLongPress:       true,
			Opener:            opener,
		},
	)
}

func (a *App) bindMessageSwipe(cx *core.Scope, row *messageRowContent, openReactions func()) *horizontalSwipe {
	msgAt := row.message
	can := func(action config.MessageSwipeAction) bool {
		if action == config.SwipeDisabled || a.hasSelectedMessagesUntracked() {
			return false
		}
		m := msgAt()
		if !isRealPersistableEvent(m) {
			return false
		}
		switch action {
		case config.SwipeReply:
			return !m.IsIgnored && m.SendError == "" && a.canComposeIn(m.RoomID)
		case config.SwipeReact:
			return a.canOpenReactionPicker(m)
		}
		return false
	}
	var startKey string
	commit := func(action config.MessageSwipeAction) {
		if row.snapshot().Key != startKey {
			return
		}
		switch action {
		case config.SwipeReply:
			m := msgAt()
			cs := a.composerForMessage(m)
			if row.inThread {
				cs = a.threadComposer
			}
			a.startReplyToMessage(cs, m)
		case config.SwipeReact:
			openReactions()
		}
	}
	swipe := newHorizontalSwipe(cx, horizontalSwipeConfig{
		CanSwipeLeft:  func() bool { return can(a.swipeLeft.Get()) },
		CanSwipeRight: func() bool { return can(a.swipeRight.Get()) },
		OnBegin: func() {
			startKey = row.snapshot().Key
			a.noteInput()
		},
		OnCommitLeft:  func() { commit(a.swipeLeft.Get()) },
		OnCommitRight: func() { commit(a.swipeRight.Get()) },
	})
	row.swipeStyle = &core.AnimatedStyle{TranslateX: swipe.TranslateX}
	row.fade = func() core.Node {
		return core.Show{
			When: func() bool { return swipe.Direction.Get() != swipeDirNone },
			Then: func(*core.Scope) core.Node {
				distance := float64(uiPt(cx, swipe.cfg.Threshold)) / 3
				fade := core.Interpolate(swipe.TranslateX, core.Interpolation{
					Input: []float64{-distance, 0, distance}, Output: []float64{1, 0, 1},
				})
				return core.View{
					StyleFunc: func() core.Style {
						p := a.roles()
						bg := p.View
						if m := msgAt(); m != nil && m.EventID != "" && a.highlightedEvent != nil && a.highlightedEvent.Get() == m.EventID {
							bg = p.Active.Over(bg)
						}
						if row.hovered() {
							bg = p.Hover.Over(bg)
						}
						style := core.Style{
							Position:      core.Absolute,
							Top:           core.Pt(0),
							Bottom:        core.Pt(0),
							PhysicalEdges: core.PhysicalEdges{Inset: core.SideLeft | core.SideRight},
							Width:         core.Pt(uiPt(cx, 28)),
							PointerEvents: core.PointerEventsNone,
							Animated:      &core.AnimatedStyle{Opacity: fade},
							Gradients: []core.Gradient{{
								Angle: 90,
								Stops: []core.ColorStop{
									{Color: bg, At: core.Pct(0)},
									{Color: bg.Faded(0.75), At: core.Pct(35)},
									{Color: core.Transparent, At: core.Pct(100)},
								},
							}},
						}
						if swipe.Direction.Get() == swipeDirRight {
							style.Right = core.Pt(0)
							style.Gradients[0].Angle = 270
						} else {
							style.Left = core.Pt(0)
						}
						return style
					},
				}
			},
		}
	}
	return swipe
}

func (a *App) messageSwipeIndicator(row *messageRowContent, swipe *horizontalSwipe, dir horizontalSwipeDirection, action func() config.MessageSwipeAction) core.Node {
	return core.Show{
		When: func() bool { return swipe.Direction.Get() == dir },
		Then: func(cx *core.Scope) core.Node {
			icon, testID := lucide.Reply, "message-swipe-reply-indicator"
			if action() == config.SwipeReact {
				icon, testID = lucide.FaceSlightlySmiling, "message-swipe-react-indicator"
			}
			distance := float64(uiPt(cx, swipe.cfg.Threshold))
			pull := []float64{-distance, 0, distance}
			opacity := core.Interpolate(swipe.TranslateX, core.Interpolation{Input: pull, Output: []float64{1, 0, 1}})
			scale := core.Interpolate(swipe.TranslateX, core.Interpolation{Input: pull, Output: []float64{1, 0.7, 1}})
			indicator := &core.AnimatedStyle{Opacity: opacity, ScaleX: scale, ScaleY: scale}
			return core.View{
				TestID: testID,
				StyleFunc: func() core.Style {
					box := row.box()
					style := core.Style{
						Position:       core.Absolute,
						Top:            core.Pt(0),
						Bottom:         core.Pt(0),
						JustifyContent: core.JustifyCenter,
						AlignItems:     core.AlignCenter,
						PointerEvents:  core.PointerEventsNone,
					}
					// The avatar gutter stays fixed at the start of the row.
					if (dir == swipeDirRight) != cx.Env().RTL() {
						style.Left = core.Pt(box.padL + uiPt(cx, messageAvatarSize+messageAvatarGap))
					} else {
						style.Right = core.Pt(box.padR)
					}
					return style
				},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							p := a.roles()
							bg := p.Fill
							if swipe.Armed.Get() {
								bg = p.Accent
							}
							return core.Style{
								Width:          core.Pt(uiPt(cx, 28)),
								Height:         core.Pt(uiPt(cx, 28)),
								CornerRadius:   uiPt(cx, 999),
								Background:     bg,
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
								Animated:       indicator,
								Transition:     motionTransitionBg(),
							}
						},
						Children: []core.Node{
							core.Icon{
								SVG: icon(),
								StyleFunc: func() core.Style {
									p := a.roles()
									c := p.TextSecondary
									if swipe.Armed.Get() {
										c = p.OnAccent
									}
									return core.Style{FontSize: uiPt(cx, 14), Color: c}
								},
							},
						},
					},
				},
			}
		},
	}
}

func (a *App) messageSelectionIndicator(row *messageRowContent) core.Node {
	return core.Show{
		When: row.selected,
		Then: func(*core.Scope) core.Node {
			return core.View{
				TestID:        "message-selection-indicator",
				PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					box := row.box()
					fade := a.selectionFade()
					left := a.uiPt(core.Points(4))
					if box.padL < a.uiPt(16) {
						left = a.uiPt(3)
					}
					return core.Style{
						Position:     core.Absolute,
						Top:          core.Pt(a.uiPt(4)),
						Bottom:       core.Pt(a.uiPt(4)),
						Left:         core.Pt(left),
						Opacity:      fade.Opacity,
						Transition:   fade.Transition,
						Width:        core.Pt(a.uiPt(4)),
						CornerRadius: a.uiPt(999),
						Background:   a.roles().Accent,
					}
				},
			}
		},
	}
}

func (a *App) messageSelectedTranslationPopup(cx *core.Scope, signal *core.Signal[*selectedTextTranslation]) core.Node {
	return core.Show{
		When: func() bool { return signal.Get() != nil },
		Then: func(overlayCx *core.Scope) core.Node {
			return core.Overlay{
				TestID: "selected-text-translation",
				AnchorBounds: func() core.Bounds {
					if st := signal.Get(); st != nil {
						return st.Bounds
					}
					return core.Bounds{}
				},
				Placement: core.PlaceBottom,
				Align:     core.AlignStart,
				Offset:    uiPt(overlayCx, 8),
				Margin:    uiPt(overlayCx, 8),
				OnPressOutside: func(core.Point) {
					dismissSelectedTextTranslation(signal)
				},
				OnCancel: func() {
					dismissSelectedTextTranslation(signal)
				},
				StyleFunc: func() core.Style {
					p := a.roles()
					return core.Style{
						Direction:    core.Column,
						Gap:          uiPt(overlayCx, 6),
						Padding:      edgesXY(uiPt(overlayCx, 12), uiPt(overlayCx, 10)),
						MinWidth:     core.Pt(uiPt(overlayCx, 120)),
						MaxWidth:     core.Pt(uiPt(overlayCx, 360)),
						CornerRadius: uiPt(overlayCx, 10),
						Background:   p.Popover,
						BorderWidth:  1,
						BorderColor:  p.Border,
						Shadows:      []core.BoxShadow{{Offset: core.Point{Y: uiPt(overlayCx, 4)}, Blur: uiPt(overlayCx, 14), Color: p.Shadow}},
					}
				},
				Children: []core.Node{
					core.Show{
						When: func() bool {
							st := signal.Get()
							return st != nil && st.Loading
						},
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: uiPt(cx, 8)},
								Children: []core.Node{
									nsui.Spinner{Size: uiPt(cx, 14), LineWidth: uiPt(cx, 1.8), Tint: func() core.Color { return a.roles().TextMuted }},
									core.Text{Content: locales.TranslationLoading(cx), Style: core.Style{FontSize: uiPt(cx, 13), Color: theme.ColorTextMuted}},
								},
							}
						},
						Else: func(cx *core.Scope) core.Node {
							return core.Scroll{
								Style: core.Style{MaxHeight: core.Pt(uiPt(cx, 220))},
								Children: []core.Node{
									core.Text{
										ContentFunc: func() string {
											if st := signal.Get(); st != nil {
												return st.Result
											}
											return ""
										},
										Selectable: core.SelectableOn,
										Style: core.Style{
											FontSize:       uiPt(cx, 13.5),
											Color:          theme.ColorText,
											SelectionColor: a.roles().Selection,
										},
									},
								},
							}
						},
					},
				},
			}
		},
	}
}

func (a *App) messageRowSelectionBar(cx *core.Scope, row *messageRowContent, selectedText *core.LinkedSignal[string], selectionBounds *core.LinkedSignal[core.Bounds]) core.Node {
	return core.Show{
		When: func() bool {
			return !isMobilePlatform(cx) && a.hasSelectedMessages() && row.selected() && selectedText.Get() != "" && selectionBounds.Get().Size.Height > 0
		},
		Then: func(barCx *core.Scope) core.Node {
			return core.Overlay{
				TestID:       "message-text-selection-bar",
				AnchorBounds: selectionBounds.Get,
				Placement:    core.PlaceTop,
				Align:        core.AlignCenter,
				Offset:       uiPt(barCx, 8),
				Margin:       uiPt(barCx, 8),
				Style: core.Style{
					Direction:    core.Row,
					AlignItems:   core.AlignCenter,
					Gap:          uiPt(barCx, 2),
					Padding:      edgesXY(uiPt(barCx, 4), uiPt(barCx, 4)),
					CornerRadius: uiPt(barCx, 10),
					Background:   theme.ColorPopover,
					BorderWidth:  1,
					BorderColor:  theme.ColorBorder,
					Shadows:      []core.BoxShadow{{Offset: core.Point{Y: uiPt(barCx, 4)}, Blur: uiPt(barCx, 14), Color: theme.ColorShadow}},
				},
				Children: []core.Node{
					core.View{
						TestID:  "message-text-selection-copy",
						NoFocus: true,
						OnPress: func(core.PressEvent) {
							if txt := selectedText.GetUntracked(); txt != "" {
								barCx.SetClipboard(txt)
								barCx.ClearTextSelection()
								a.showToast(locales.MsgCopied(barCx))
							}
						},
						Style: core.Style{
							Direction:    core.Row,
							AlignItems:   core.AlignCenter,
							Gap:          uiPt(barCx, 6),
							Padding:      edgesXY(uiPt(barCx, 10), uiPt(barCx, 6)),
							CornerRadius: uiPt(barCx, 7),
							Background:   core.Transparent,
							Cursor:       core.CursorPointer,
							Hover:        &core.Style{Background: theme.ColorHover},
							Active:       &core.Style{Background: theme.ColorActive},
						},
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.Copy(),
								Style: core.Style{FontSize: uiPt(barCx, 14), Color: theme.ColorText},
							},
							core.Text{
								ContentFunc: func() string { return locales.InputMenuCopy(barCx) },
								Style:       core.Style{FontSize: uiPt(barCx, 13), FontWeight: core.FontWeightMedium, Color: theme.ColorText},
							},
						},
					},
				},
			}
		},
	}
}

func (a *App) messageHeader(cx *core.Scope, row *messageRowContent) core.Node {
	if row.pool.compact {
		return nil
	}
	msgAt := row.message
	senderIDFn := func() id.UserID {
		if m := msgAt(); m != nil {
			return m.Sender
		}
		return ""
	}
	msgRoomIDFn := func() id.RoomID {
		if m := msgAt(); m != nil {
			return m.RoomID
		}
		return ""
	}
	senderPowerLevel := a.rowSenderPowerLevel(cx, msgAt)
	return core.Show{
		When: func() bool { return !emoteReplacesHeader(msgAt()) },
		Then: func(cx *core.Scope) core.Node {
			senderText := func(selectable bool) core.Text {
				t := core.Text{
					ContentFunc: func() string {
						if m := msgAt(); m != nil {
							return m.DisplayAccount().DisplayName()
						}
						return ""
					},
					MaxLines:      1,
					EllipsizeMode: core.EllipsizeTail,
					StyleFunc: func() core.Style {
						idx := 0
						if m := msgAt(); m != nil {
							idx = m.DisplayAccount().ColorIndex()
						}
						st := core.Style{
							FlexShrink: core.Shrink(1),
							MinWidth:   core.Pt(0),
							FontSize:   a.chatTextPt(uiPt(cx, 14)),
							FontWeight: core.FontWeightBold,
							Color:      a.roles().IdentityColor(idx),
						}
						if selectable {
							st.SelectionColor = a.roles().Selection
						}
						return st
					},
				}
				if selectable {
					t.TestID = "message-sender-selectable"
					t.Selectable = core.SelectableOn
				}
				return t
			}
			var sender core.Node = senderText(false)
			if !row.displayOnly {
				senderLabel := sender
				sender = core.Show{
					When: a.hasSelectedMessages,
					Then: func(selCx *core.Scope) core.Node {
						return core.View{
							Ref:             row.senderRef,
							Selectable:      true,
							TouchPassive:    true,
							OnTouch:         a.markSelectableTextTouch,
							OnTextSelection: row.onSelection(row.senderRef),
							Style: core.Style{
								FlexShrink: core.Shrink(1),
								MinWidth:   core.Pt(0),
								MaxWidth:   core.Pct(100),
							},
							Children: []core.Node{senderText(true)},
						}
					},
					Else: func(cx *core.Scope) core.Node {
						return a.adwUserContextMenu(
							cx,
							core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
							senderIDFn,
							msgRoomIDFn,
							core.View{
								LabelFunc: func() string { return locales.MsgViewUserDetails(cx) },
								OnPress: func(core.PressEvent) {
									if m := msgAt(); m != nil && m.Sender != "" {
										a.openUserDetails(cx, m.Sender, m.RoomID)
									}
								},
								Style: core.Style{
									FlexShrink:   core.Shrink(1),
									MinWidth:     core.Pt(0),
									MaxWidth:     core.Pct(100),
									CornerRadius: uiPt(cx, 4),
									Hover:        &core.Style{Opacity: core.Alpha(0.82)},
								},
								Children: []core.Node{
									senderLabel,
								},
							},
						)
					},
				}
			}
			return core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignBaseline,
					Gap:        uiPt(cx, 8),
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        uiPt(cx, 5),
							FlexShrink: core.Shrink(1),
							MinWidth:   core.Pt(0),
						},
						Children: []core.Node{
							sender,
							core.Show{
								When: func() bool {
									m := msgAt()
									if m == nil || m.PerMessageProfile == nil || m.DisplayName() == "" {
										return false
									}
									return m.DisplayName() != m.DisplayAccount().DisplayName()
								},
								Then: func(*core.Scope) core.Node {
									return core.View{
										Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: uiPt(cx, 4), FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
										Children: []core.Node{
											core.Text{
												ContentFunc: func() string { return "|" },
												MaxLines:    1,
												StyleFunc: func() core.Style {
													return core.Style{FlexShrink: core.NoShrink, FontSize: a.chatTextPt(uiPt(cx, 11.5)), Color: a.roles().TextSubtle}
												},
											},
											core.Text{
												ContentFunc: func() string {
													if m := msgAt(); m != nil {
														return m.DisplayName()
													}
													return ""
												},
												MaxLines:      1,
												EllipsizeMode: core.EllipsizeTail,
												StyleFunc: func() core.Style {
													idx := 0
													if m := msgAt(); m != nil {
														idx = m.ColorIndex()
													}
													return core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: a.chatTextPt(uiPt(cx, 11.5)), FontWeight: core.FontWeightMedium, Color: a.roles().IdentityColor(idx)}
												},
											},
										},
									}
								},
							},
							a.adwRoleShieldBadge(cx, senderPowerLevel.Get),
						},
					},
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Direction:     core.Row,
								AlignItems:    core.AlignBaseline,
								Gap:           uiPt(cx, 8),
								AutoMargin:    core.SideLeft,
								FlexShrink:    core.NoShrink,
								PointerEvents: row.pointerEvents(),
							}
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string {
									if m := msgAt(); m != nil {
										return locales.TimeShort(cx, m.Timestamp.Local())
									}
									return ""
								},
								MaxLines: 1,
								StyleFunc: func() core.Style {
									return core.Style{
										FlexShrink: core.NoShrink,
										FontSize:   a.chatTextPt(uiPt(cx, 11.5)),
										Color:      a.roles().TextSubtle,
									}
								},
							},
							a.messageBadges(cx, row, false),
						},
					},
				},
			}
		},
	}
}

func (a *App) messageCompactTimestamp(row *messageRowContent) core.Node {
	if row.displayOnly || !row.pool.compact {
		return nil
	}
	msgAt := row.message
	return core.Show{
		When: func() bool {
			m := msgAt()
			return row.hovered() && !a.hasSelectedMessages() && m != nil && !m.Timestamp.IsZero()
		},
		Then: func(tsCx *core.Scope) core.Node {
			return core.View{
				PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					box := row.box()
					return core.Style{
						Position:       core.Absolute,
						Top:            core.Pt(0),
						Right:          core.Pt(0),
						Width:          core.Pt(uiPt(tsCx, messageAvatarSize) + box.padL - uiPt(tsCx, 4)),
						Height:         core.Pt(a.chatTextPt(uiPt(tsCx, 21))),
						AlignItems:     core.AlignEnd,
						JustifyContent: core.JustifyCenter,
					}
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							if m := msgAt(); m != nil && !m.Timestamp.IsZero() {
								return locales.TimeShort(tsCx, m.Timestamp.Local())
							}
							return ""
						},
						MaxLines: 1,
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize:    min(a.chatTextPt(uiPt(tsCx, 10.5)), uiPt(tsCx, 12)),
								FontVariant: core.FontTabularNums,
								Color:       a.roles().TextSubtle,
								TextAlign:   core.TextAlignRight,
							}
						},
					},
				},
			}
		},
	}
}

func (a *App) messageForwardLabel(cx *core.Scope, row *messageRowContent) core.Node {
	if !row.displayOnly {
		return a.forwardAttribution(row.message)
	}
	m := row.message()
	if m == nil || m.Forward == nil {
		return nil
	}
	label := locales.MsgForwardedMessage(cx)
	if m.Forward.Sender != "" {
		name := m.Forward.SenderName
		if name == "" {
			name = string(m.Forward.Sender)
		}
		label = locales.MsgForwardedFrom(cx, name)
	}
	return core.Text{Content: label, Style: core.Style{FontSize: a.chatTextPt(uiPt(cx, 12.5)), Color: theme.ColorTextMuted}}
}

type replySnippetPlacement uint8

const (
	snippetMessage replySnippetPlacement = iota
	snippetComposer
	snippetPinned
)

func (a *App) replySnippet(doc func() (textview.Document, []state.PreviewThumb), placement replySnippetPlacement) core.Node {
	return a.richPreviewTextView(doc, 1, func() core.Style {
		style := core.Style{FontSize: a.uiPt(12.5), Color: theme.ColorTextMuted}
		if placement != snippetPinned {
			style.FlexGrow = 1
			style.MinWidth = core.Pt(0)
		}
		if placement == snippetMessage {
			style.FontSize = a.chatTextPt(style.FontSize)
		}
		return style
	}, a.uiPt(16))
}

func (a *App) messageReply(row *messageRowContent) core.Node {
	msgAt := row.message
	return core.Show{
		When: func() bool {
			m := msgAt()
			return m != nil && m.ReplyTo != nil
		},
		Then: func(cx *core.Scope) core.Node {
			if row.displayOnly {
				ref := msgAt().ReplyTo
				var sender core.Node
				if ref.Sender != "" && (!ref.IsIgnored || a.chatIgnoredMessagesMode().ShowsSender()) {
					sender = core.Text{
						Content:  format.ReplySenderName(locales.For(cx), ref),
						MaxLines: 1,
						Style:    core.Style{FontSize: a.chatTextPt(uiPt(cx, 12.5)), Color: theme.ColorText},
					}
				}
				return core.View{
					Style: core.Style{Direction: core.Row, Gap: uiPt(cx, 7), Margin: core.Edges{Left: uiPt(cx, 18), Bottom: uiPt(cx, 4)}},
					Children: []core.Node{
						core.Icon{SVG: lucide.Reply(), Style: core.Style{FontSize: uiPt(cx, 12), Color: theme.ColorTextMuted}},
						sender,
						a.messageReplySnippet(cx, msgAt),
					},
				}
			}
			replyMenuOpen := core.NewSignal(cx, false)
			return core.View{
				StyleFunc: func() core.Style {
					return core.Style{
						Direction:     core.Row,
						AlignItems:    core.AlignCenter,
						Gap:           uiPt(cx, 7),
						Margin:        core.Edges{Left: uiPt(cx, 18), Bottom: uiPt(cx, 4)},
						PointerEvents: a.messageContentPointerEvents(),
					}
				},
				Children: []core.Node{
					// Curved reply spine stays anchored above the stationary avatar gutter.
					core.View{
						Style: core.Style{
							Width:       core.Pt(uiPt(cx, 22)),
							Height:      core.Pt(uiPt(cx, 10)),
							Borders:     core.Edges{Left: uiPt(cx, 2), Top: uiPt(cx, 2)},
							BorderColor: theme.ColorFillStrong,
							CornerRadii: core.Corners{TopLeft: uiPt(cx, 7)},
							Margin:      core.Edges{Top: uiPt(cx, 5)},
							FlexShrink:  core.NoShrink,
						},
					},
					core.View{
						Style: core.Style{
							FlexGrow: 1,
							MinWidth: core.Pt(0),
							Position: core.Relative,
							Overflow: core.Hidden,
						},
						Children: []core.Node{
							core.View{
								Style: core.Style{
									Direction:  core.Row,
									AlignItems: core.AlignCenter,
									Gap:        uiPt(cx, 7),
									Animated:   row.swipeStyle,
								},
								Children: []core.Node{
									// Individual interactive pill for the replied-to user
									core.Show{
										When: func() bool {
											m := msgAt()
											if m == nil || m.ReplyTo == nil || m.ReplyTo.Sender == "" {
												return false
											}
											return !m.ReplyTo.IsIgnored || a.chatIgnoredMessagesMode().ShowsSender()
										},
										Then: func(cx *core.Scope) core.Node {
											return a.adwUserPill(cx, adwUserPillOptions{
												TextScale: a.chatTextScaleFactor,
												UserID: func() id.UserID {
													if m := msgAt(); m != nil && m.ReplyTo != nil {
														return m.ReplyTo.Sender
													}
													return ""
												},
												RoomID: func() id.RoomID {
													if m := msgAt(); m != nil {
														return m.RoomID
													}
													return a.selectedRoom.Get()
												},
												FallbackName: func() string {
													if m := msgAt(); m != nil && m.ReplyTo != nil {
														return format.ReplySenderName(locales.For(cx), m.ReplyTo)
													}
													return ""
												},
												FallbackAbbr: func() string {
													if m := msgAt(); m != nil && m.ReplyTo != nil {
														return m.ReplyTo.SenderAbbr
													}
													return ""
												},
												FallbackMXC: func() id.ContentURIString {
													if m := msgAt(); m != nil && m.ReplyTo != nil {
														return m.ReplyTo.SenderAvatarMXC
													}
													return ""
												},
												FallbackColor: func() int {
													if m := msgAt(); m != nil && m.ReplyTo != nil {
														return m.ReplyTo.ColorIndex
													}
													return 0
												},
												LabelFormat: func(name string) string { return locales.MsgRepliedUserLabel(cx, name) },
												Opacity:     replyUserPillOpacity,
											})
										},
									},
									// Clickable replied-to snippet (left-click jumps to original message;
									// right-click opens the replied-to message's context menu)
									a.adwReplySnippetContextMenu(
										cx,
										core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
										func(open bool, _ base.Reason) {
											replyMenuOpen.Set(open)
										},
										core.View{
											LabelFunc: func() string { return locales.ChatJumpToReplied(cx) },
											Tooltip:   a.tooltipFunc(func() string { return locales.ChatJumpToMessage(cx) }),
											OnMouseDown: func(e core.MouseButtonEvent) {
												if a.backMouseButton(cx, e) {
													return
												}
												a.activate()
												if e.Button == core.MouseButtonMiddle {
													a.noteInput()
													if m := msgAt(); m != nil && m.ReplyTo != nil && a.canComposeIn(m.RoomID) {
														if target, _ := a.resolveReplyTargetMessage(m.RoomID, m.ReplyTo); target != nil && target.EventID != "" {
															cs := a.composerForMessage(target)
															if row.inThread {
																cs = a.threadComposer
															}
															a.startReplyToMessage(cs, target)
														}
													}
												}
											},
											OnPress: func(core.PressEvent) {
												if m := msgAt(); m != nil && m.ReplyTo != nil && m.ReplyTo.EventID != "" {
													if m.ReplyTo.IsIgnored && !a.chatIgnoredMessagesMode().ShowsPlaceholder() {
														a.showToast(locales.MsgIgnored(cx))
														return
													}
													var from id.EventID
													if !row.inThread {
														from = m.EventID
													}
													a.jumpToMessageFromWithSource(m.RoomID, m.ReplyTo.EventID, from, jumpSourceReply)
												}
											},
											StyleFunc: func() core.Style {
												p := a.roles()
												bg := core.Transparent
												hoverBG := p.Hover
												if replyMenuOpen.Get() {
													bg = p.Active
													hoverBG = p.Active
												}
												return core.Style{
													Width:        core.Pct(100),
													Direction:    core.Row,
													AlignItems:   core.AlignCenter,
													Padding:      edgesXY(uiPt(cx, 6), uiPt(cx, 2)),
													CornerRadius: uiPt(cx, 6),
													Background:   bg,
													Cursor:       core.CursorPointer,
													Hover:        &core.Style{Background: hoverBG},
													Transition: core.Transition{
														Duration:   motionPane,
														Easing:     snappyCurve,
														Properties: core.TransitionBackground,
													},
												}
											},
											Children: []core.Node{
												a.messageReplySnippet(cx, msgAt),
											},
										},
										func() (*state.Message, bool) {
											if m := msgAt(); m != nil && m.ReplyTo != nil {
												return a.resolveReplyTargetMessage(m.RoomID, m.ReplyTo)
											}
											return nil, false
										},
										func() id.EventID {
											if row.inThread {
												return ""
											}
											if m := msgAt(); m != nil {
												return m.EventID
											}
											return ""
										},
									),
								},
							},
							row.fade(),
						},
					},
				},
			}
		},
	}
}

func (a *App) messageReplySnippet(cx *core.Scope, msgAt func() *state.Message) core.Node {
	return a.replySnippet(
		func() (textview.Document, []state.PreviewThumb) {
			m := msgAt()
			if m == nil || m.ReplyTo == nil {
				return textview.Document{}, nil
			}
			p := a.roles()
			return a.replyPreviewDoc(locales.For(cx), m.RoomID, m.ReplyTo, p.View, p.TextMuted)
		},
		snippetMessage,
	)
}

type messageMeta struct {
	sending, updating, edited bool
	sharedKey, trust          bool
	translated, showing       bool
	inBody, trailing          bool
}

func (a *App) projectMessageMeta(cx *core.Scope, row *messageRowContent) func() messageMeta {
	return core.NewMemo(cx, func() messageMeta {
		m := row.message()
		if m == nil {
			return messageMeta{}
		}
		meta := messageMeta{
			sending:   m.IsPending && m.SendError == "" && !m.IsRedacted,
			edited:    m.IsEdited && !m.IsRedacted,
			sharedKey: m.KeySharedBy != "" && !m.IsRedacted,
			trust:     m.SenderTrustWarning != state.NoTrustWarning && !m.IsRedacted,
			inBody:    row.pool.compact || emoteReplacesHeader(m),
		}
		if !row.displayOnly {
			meta.updating = a.messageOpRunning(pinOp(m.EventID)) || a.messageOpRunning(editOp(m.EventID))
			if cur, ok := row.replacement(); ok {
				meta.showing = !cur.Hidden
				meta.translated = meta.showing || a.isRoomTranslationActive(m.RoomID)
			}
		}
		meta.trailing = len(m.Receipts) > 0 ||
			row.pool.compact && (meta.sending || meta.updating || meta.edited) ||
			meta.inBody && (meta.sharedKey || meta.trust || meta.translated)
		return meta
	}).Get
}

func (a *App) messageBadges(cx *core.Scope, row *messageRowContent, inBody bool) core.Node {
	msgAt, meta := row.message, row.meta
	translatedBadge := func(*core.Scope) core.Node {
		return core.View{
			Role: core.RoleButton,
			LabelFunc: func() string {
				if meta().showing {
					return locales.TranslationShowOriginal(cx)
				}
				return locales.TranslationShowTranslation(cx)
			},
			Tooltip: a.tooltipFunc(func() string {
				if meta().showing {
					return locales.TranslationShowOriginal(cx)
				}
				return locales.TranslationShowTranslation(cx)
			}),
			OnPress: func(core.PressEvent) {
				if meta().showing {
					a.hideMessageTranslation(msgAt())
				} else {
					a.showMessageTranslation(msgAt())
				}
			},
			Style: core.Style{
				AlignSelf:  core.AlignCenter,
				FlexShrink: core.NoShrink,
				Cursor:     core.CursorPointer,
				Hover:      &core.Style{Opacity: core.Alpha(0.82)},
			},
			Children: []core.Node{
				core.Icon{
					SVG: lucide.Languages(),
					StyleFunc: func() core.Style {
						p := a.roles()
						c := p.TextFaint
						if meta().showing {
							c = p.TextSecondary
						}
						return core.Style{FontSize: a.chatTextPt(uiPt(cx, 12)), Color: c}
					},
				},
			},
		}
	}
	updatingBadge := func(*core.Scope) core.Node {
		return nsui.Spinner{Size: uiPt(cx, 11), LineWidth: uiPt(cx, 1.5), Tint: func() core.Color { return a.roles().TextSubtle }}
	}

	sendingBadge := func(showLabel bool) core.Node {
		children := []core.Node{
			nsui.Spinner{
				Size:      uiPt(cx, 11),
				LineWidth: uiPt(cx, 1.5),
				Tint:      func() core.Color { return a.roles().TextSubtle },
			},
		}
		if showLabel {
			children = append(children, core.Text{
				ContentFunc: func() string { return locales.MsgSending(cx) },
				MaxLines:    1,
				StyleFunc: func() core.Style {
					return core.Style{
						// The label's baseline, not the spinner's bottom, lines the badge up with the header timestamp.
						AlignSelf:  core.AlignBaseline,
						FontSize:   a.chatTextPt(uiPt(cx, 11.5)),
						Color:      a.roles().TextSubtle,
						FlexShrink: core.NoShrink,
					}
				},
			})
		}
		return core.View{
			LabelFunc: func() string { return locales.MsgSending(cx) },
			Tooltip:   a.tooltipFunc(func() string { return locales.MsgSendingEllipsis(cx) }),
			Style: core.Style{
				Direction:  core.Row,
				AlignItems: core.AlignCenter,
				Gap:        uiPt(cx, 4),
				FlexShrink: core.NoShrink,
			},
			Children: children,
		}
	}
	editedTooltip := func() string {
		if m := msgAt(); m != nil && !m.EditedAt.IsZero() {
			return locales.MsgEditedAt(cx, locales.TimeShort(cx, m.EditedAt.Local()))
		}
		return locales.MsgEdited(cx)
	}

	editedBadge := func() core.Node {
		children := []core.Node{
			core.Icon{
				SVG: lucide.Pencil(),
				StyleFunc: func() core.Style {
					return core.Style{
						FontSize:   a.chatTextPt(uiPt(cx, 11)),
						Color:      a.roles().TextSubtle,
						FlexShrink: core.NoShrink,
					}
				},
			},
			core.Show{
				When: func() bool {
					m := msgAt()
					return m != nil && !m.EditedAt.IsZero()
				},
				Then: func(*core.Scope) core.Node {
					return core.Text{
						ContentFunc: func() string {
							if m := msgAt(); m != nil && !m.EditedAt.IsZero() {
								return locales.TimeShort(cx, m.EditedAt.Local())
							}
							return ""
						},
						MaxLines: 1,
						StyleFunc: func() core.Style {
							return core.Style{
								// The time's baseline, not the icon's bottom, lines the badge up with the header timestamp.
								AlignSelf:  core.AlignBaseline,
								FontSize:   a.chatTextPt(uiPt(cx, 11.5)),
								Color:      a.roles().TextSubtle,
								FlexShrink: core.NoShrink,
							}
						},
					}
				},
			},
		}
		return core.View{
			LabelFunc: func() string { return locales.MsgEdited(cx) },
			Tooltip:   a.tooltipFunc(editedTooltip),
			Style: core.Style{
				Direction:  core.Row,
				AlignItems: core.AlignCenter,
				Gap:        uiPt(cx, 3),
				FlexShrink: core.NoShrink,
			},
			Children: children,
		}
	}

	trustBadge := func(svg *core.SVG, label func() string, user func(*state.Message) id.UserID) core.Node {
		return core.View{
			LabelFunc: label,
			Tooltip:   a.tooltipFunc(label),
			Role:      core.RoleButton,
			OnPress: func(core.PressEvent) {
				if m := msgAt(); m != nil && user(m) != "" {
					a.openUserDetails(cx, user(m), m.RoomID)
				}
			},
			Style: core.Style{
				AlignSelf:  core.AlignCenter,
				FlexShrink: core.NoShrink,
				Hover:      &core.Style{Opacity: core.Alpha(0.82)},
			},
			Children: []core.Node{
				core.Icon{
					SVG: svg,
					StyleFunc: func() core.Style {
						return core.Style{FontSize: a.chatTextPt(uiPt(cx, 12)), Color: a.roles().TextSubtle}
					},
				},
			},
		}
	}
	senderTrustBadge := func() core.Node {
		sender := func(m *state.Message) id.UserID { return m.Sender }
		return core.Show{
			When: func() bool {
				m := msgAt()
				return m != nil && m.SenderTrustWarning == state.UnconfirmedAuthenticity
			},
			Then: func(cx *core.Scope) core.Node {
				return trustBadge(lucide.Lock(), func() string { return locales.MsgUnconfirmedAuthenticity(cx) }, sender)
			},
			Else: func(cx *core.Scope) core.Node {
				return trustBadge(lucide.ShieldAlert(), func() string { return locales.MsgSenderDeviceInsecure(cx) }, sender)
			},
		}
	}
	sharedKeyBadge := func(cx *core.Scope) core.Node {
		return trustBadge(lucide.Lock(), func() string {
			if m := msgAt(); m != nil {
				displayName := readMembers(a, func(st *state.Store) string {
					for _, member := range st.Members[m.RoomID] {
						if member.UserID == m.KeySharedBy && member.DisplayName != "" {
							return member.DisplayName
						}
					}
					return ""
				})
				name := string(m.KeySharedBy)
				if displayName != "" {
					name = locales.UserNameWithID(cx, state.NameBesideUserID(displayName, m.KeySharedBy), name)
				}
				return locales.MsgKeysSharedBy(cx, name)
			}
			return ""
		}, func(m *state.Message) id.UserID { return m.KeySharedBy })
	}
	trust := core.Group{
		core.Show{When: func() bool { return meta().inBody == inBody && meta().sharedKey }, Then: sharedKeyBadge},
		core.Show{When: func() bool { return meta().inBody == inBody && meta().trust }, Then: func(*core.Scope) core.Node { return senderTrustBadge() }},
	}
	stateBadges := core.Group{
		core.Show{When: func() bool { return meta().sending }, Then: func(*core.Scope) core.Node { return sendingBadge(!inBody) }},
		core.Show{When: func() bool { return meta().updating }, Then: updatingBadge},
		core.Show{When: func() bool { return meta().edited }, Then: func(*core.Scope) core.Node { return editedBadge() }},
	}
	translationBadge := core.Show{When: func() bool { return meta().inBody == inBody && meta().translated }, Then: translatedBadge}
	if !inBody {
		return core.Group{trust, stateBadges, translationBadge}
	}
	if !row.pool.compact {
		return core.Group{trust, translationBadge}
	}
	return core.Group{stateBadges, trust, translationBadge}
}

func (a *App) messageFailureBar(msgAt func() *state.Message) core.Node {
	retrySendAction := func() { a.retryFailedMessage(msgAt()) }
	cancelSendAction := func() { a.cancelSending(msgAt()) }
	rerequestKeyAction := func() { a.rerequestMessageKey(msgAt()) }
	actionChip := func(testID string, icon func() *core.SVG, label func() string, destructive bool, busy func() bool, onPress func()) core.Node {
		glyph := core.Icon{
			SVG: icon(),
			StyleFunc: func() core.Style {
				p := a.roles()
				c := p.Text
				if destructive {
					c = p.Danger
				}
				return core.Style{FontSize: a.chatTextPt(a.uiPt(11.5)), Color: c, FlexShrink: core.NoShrink}
			},
		}
		var lead core.Node = glyph
		if busy != nil {
			lead = core.Show{
				When: busy,
				Then: func(*core.Scope) core.Node {
					return nsui.Spinner{Size: a.uiPt(11.5), LineWidth: a.uiPt(1.5), Tint: func() core.Color { return a.roles().Text }}
				},
				Else: func(*core.Scope) core.Node { return glyph },
			}
		}
		return core.View{
			TestID:    testID,
			LabelFunc: label,
			Role:      core.RoleButton,
			OnPress:   func(core.PressEvent) { onPress() },
			Style: core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          a.uiPt(4),
				Padding:      edgesXY(a.uiPt(8), a.uiPt(3)),
				CornerRadius: a.uiPt(6),
				Background:   theme.ColorFill,
				Cursor:       core.CursorPointer,
				Hover:        &core.Style{Background: theme.ColorFillStrong},
			},
			Children: []core.Node{
				lead,
				core.Text{
					ContentFunc: label,
					MaxLines:    1,
					StyleFunc: func() core.Style {
						p := a.roles()
						c := p.Text
						if destructive {
							c = p.Danger
						}
						return core.Style{FontSize: a.chatTextPt(a.uiPt(11.5)), FontWeight: core.FontWeightMedium, Color: c}
					},
				},
			},
		}
	}
	return core.Show{
		When: func() bool {
			m := msgAt()
			return m != nil && !m.IsRedacted && (m.SendError != "" || m.DecryptionError != "" && (canRerequestKey(m) || !a.isGuestAccount()))
		},
		Then: func(cx *core.Scope) core.Node {
			unverifiedDevice := func() bool {
				return readAccount(a, func(st *state.Store) bool {
					return accountEncryptionTrust(st.Account) != accountTrustOK
				})
			}
			failedSend := func() bool {
				m := msgAt()
				return m != nil && m.SendError != ""
			}
			return core.View{
				StyleFunc: func() core.Style {
					style := core.Style{
						Direction:     core.Row,
						AlignItems:    core.AlignCenter,
						Margin:        core.Edges{Top: uiPt(cx, 4)},
						Gap:           uiPt(cx, 8),
						PointerEvents: a.messageContentPointerEvents(),
					}
					if !failedSend() {
						style.Wrap = core.Wrap
						style.Gap = uiPt(cx, 6)
					}
					return style
				},
				Children: []core.Node{core.Show{
					When: failedSend,
					Then: func(errCx *core.Scope) core.Node {
						return core.Group{
							core.View{
								Tooltip: a.tooltipFunc(func() string {
									if m := msgAt(); m != nil && m.SendAborted {
										return locales.MsgSendAbortedHint(errCx)
									} else if m != nil && m.SendError != "" {
										return m.SendError
									}
									return locales.MsgFailedToSend(errCx)
								}),
								Style: core.Style{
									Direction:  core.Row,
									AlignItems: core.AlignCenter,
									Gap:        uiPt(errCx, 5),
									FlexShrink: core.Shrink(1),
									MinWidth:   core.Pt(0),
								},
								Children: []core.Node{
									core.Icon{
										SVG: lucide.CircleAlert(),
										StyleFunc: func() core.Style {
											return core.Style{FontSize: a.chatTextPt(uiPt(errCx, 13)), Color: a.roles().Danger, FlexShrink: core.NoShrink}
										},
									},
									core.Text{
										ContentFunc: func() string {
											if m := msgAt(); m != nil && m.SendAborted {
												return locales.MsgSendAborted(errCx)
											}
											return locales.MsgFailedToSend(errCx)
										},
										MaxLines: 1,
										StyleFunc: func() core.Style {
											return core.Style{
												FontSize:   a.chatTextPt(uiPt(errCx, 12)),
												FontWeight: core.FontWeightMedium,
												Color:      a.roles().Danger,
											}
										},
									},
								},
							},
							actionChip("", lucide.RotateCw, func() string { return locales.MsgRetry(errCx) }, false, func() bool {
								m := msgAt()
								return m != nil && a.messageOpRunning(resendOp(m.EventID))
							}, retrySendAction),
							actionChip("", lucide.X, func() string { return locales.CommonCancel(errCx) }, true, nil, cancelSendAction),
						}
					},
					Else: func(decCx *core.Scope) core.Node {
						return core.Group{
							core.Show{
								When: func() bool { return canRerequestKey(msgAt()) },
								Then: func(decCx *core.Scope) core.Node {
									return actionChip("message-rerequest-key", lucide.RotateCw, func() string { return locales.MsgRerequestKey(decCx) }, false, func() bool {
										m := msgAt()
										return m != nil && a.messageOpRunning(rerequestKeyOp(m.EventID))
									}, rerequestKeyAction)
								},
							},
							core.Show{
								When: func() bool { return !a.isGuestAccount() },
								Then: func(decCx *core.Scope) core.Node {
									return core.Show{
										When: unverifiedDevice,
										Then: func(decCx *core.Scope) core.Node {
											return actionChip("message-decrypt-verify", lucide.Shield, func() string { return locales.VerifyThisDeviceTitle(decCx) }, false, nil, func() {
												a.settingsReveal.Set(locales.SettingsSecurityMatrixEncryption(decCx))
												a.openSettingsTab("privacy")
											})
										},
										Else: func(decCx *core.Scope) core.Node {
											return actionChip("message-decrypt-recovery", lucide.KeyRound, func() string { return locales.MsgDecryptKeyRecovery(decCx) }, false, nil, func() {
												a.settingsReveal.Set(locales.SettingsSecurityGroupRecovery(decCx))
												a.openSettingsTab("privacy")
											})
										},
									}
								},
							},
						}
					},
				}},
			}
		},
	}
}
