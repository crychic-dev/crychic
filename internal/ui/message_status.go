// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

type statusGroupActor struct {
	UserID     id.UserID
	AvatarMXC  id.ContentURIString
	Abbr       string
	ColorIndex int
}

func uniqueStatusGroupActors(items []*state.Message, limit int) []statusGroupActor {
	seen := make(map[id.UserID]struct{}, limit)
	out := make([]statusGroupActor, 0, limit)
	for _, it := range items {
		actor := statusGroupActor{UserID: it.Sender, AvatarMXC: it.SenderAvatarMXC, Abbr: it.SenderAbbr, ColorIndex: it.SenderColorIdx}
		if it.IsRedacted && it.RedactedBySender != it.Sender {
			if it.RedactedByName == "" {
				continue
			}
			actor = statusGroupActor{UserID: it.RedactedBySender, Abbr: state.AbbrFor(it.RedactedByName), ColorIndex: state.ColorIndexFor(string(it.RedactedBySender))}
		} else if actor.Abbr == "" {
			actor.Abbr = state.AbbrFor(it.SenderName)
		}
		if _, ok := seen[actor.UserID]; ok || actor.UserID == "" {
			continue
		}
		seen[actor.UserID] = struct{}{}
		out = append(out, actor)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func callStatusIcon(kind state.StatusKind) *core.SVG {
	switch kind {
	case state.StatusCallVoiceInvite, state.StatusCallAnswered, state.StatusCallStarted:
		return lucide.Phone()
	case state.StatusCallVideoInvite:
		return lucide.Video()
	case state.StatusCallMissed:
		return lucide.PhoneMissed()
	default:
		return lucide.PhoneOff()
	}
}

func (a *App) statusLineNode(cx *core.Scope, kind chatRowPoolKind, msgFn func() *state.Message, roomIDFn func() id.RoomID, displayOnly bool) core.Node {
	var actorPill, targetPill core.Node
	if !displayOnly {
		actorPill = a.adwUserPill(cx, adwUserPillOptions{
			TextScale: a.chatTextScaleFactor,
			UserID: func() id.UserID {
				if cur := msgFn(); cur != nil {
					return cur.Sender
				}
				return ""
			},
			RoomID: roomIDFn,
			FallbackName: func() string {
				if cur := msgFn(); cur != nil {
					return format.StatusActorFallback(cur)
				}
				return ""
			},
		})
		targetPill = a.adwUserPill(cx, adwUserPillOptions{
			TextScale: a.chatTextScaleFactor,
			UserID: func() id.UserID {
				if cur := msgFn(); cur != nil {
					return cur.StatusTarget
				}
				return ""
			},
			RoomID: roomIDFn,
			FallbackName: func() string {
				if cur := msgFn(); cur != nil {
					return format.StatusTargetFallback(cur)
				}
				return ""
			},
		})
	}
	tip := a.tooltipFunc(func() string {
		cur := msgFn()
		if cur == nil || cur.Timestamp.IsZero() {
			return ""
		}
		return locales.DateTimeFull(cx, cur.Timestamp.Local())
	})

	textNode := core.Text{
		SpansFunc: func() []core.Span {
			return format.StatusSpans(locales.For(cx), msgFn(), actorPill, targetPill)
		},
		StyleFunc: func() core.Style {
			st := core.Style{
				MaxWidth:   core.Pct(100),
				FontSize:   a.chatTextPt(kit.Pt(cx, 12.5)),
				LineHeight: a.chatTextPt(kit.Pt(cx, 20)),
				Color:      a.roles().TextMuted,
				TextAlign:  core.TextAlignCenter,
			}
			if kind == chatRowPoolCallStatus {
				st.FlexShrink = core.Shrink(1)
				st.MinWidth = core.Pt(0)
			}
			return st
		},
	}

	var rowChildren []core.Node
	if kind == chatRowPoolCallStatus {
		rowChildren = []core.Node{
			core.View{
				Style: core.Style{
					MaxWidth:       core.Pct(100),
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Gap:            kit.Pt(cx, 6),
				},
				Children: []core.Node{
					core.Icon{
						TestID: "status-call-icon",
						SVGFunc: func() *core.SVG {
							if m := msgFn(); m != nil {
								return callStatusIcon(m.StatusKind)
							}
							return lucide.PhoneOff()
						},
						Style: core.Style{
							FontSize:   kit.Pt(cx, 13.5),
							Color:      theme.ColorTextMuted,
							FlexShrink: core.NoShrink,
						},
					},
					textNode,
				},
			},
		}
	} else {
		rowChildren = []core.Node{textNode}
	}

	rowNode := core.View{
		TestID:  "status-message-row",
		Tooltip: tip,
		Style: core.Style{
			Width:          core.Pct(100),
			Padding:        core.Edges{Left: kit.Pt(cx, 12), Right: kit.Pt(cx, 12), Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 4)},
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		Children: rowChildren,
	}
	if displayOnly {
		return rowNode
	}
	eventID := core.NewMemo(cx, func() id.EventID {
		if m := msgFn(); m != nil {
			return m.EventID
		}
		return ""
	}).Get
	var trigger core.Node = rowNode
	switch kind {
	case chatRowPoolVerificationStatus:
		// Only the answer button owns an individual verification request.
		rowNode.Style.Direction = core.Row
		rowNode.Style.Gap = kit.Pt(cx, 8)
		rowNode.Style.MinHeight = core.Pt(kit.Pt(cx, 40))
		rowNode.Children = append(rowNode.Children, core.Dynamic(func(buttonCx *core.Scope) core.Node {
			if request := eventID(); request != "" {
				return core.Group(a.verificationRequestRow(buttonCx, core.View{}, request).Children)
			}
			return nil
		}))
		trigger = rowNode
	case chatRowPoolCallStatus:
		trigger = core.Show{
			When: func() bool { m := msgFn(); return m != nil && m.StatusKind == state.StatusCallStarted },
			Then: func(cx *core.Scope) core.Node { return a.callStartedRow(cx, rowNode, roomIDFn) },
			Else: func(*core.Scope) core.Node { return rowNode },
		}
	default:
		trigger = core.Show{
			When: func() bool { return hasStateChangeDetails(msgFn()) },
			Then: func(cx *core.Scope) core.Node {
				button := rowNode
				button.Role = core.RoleButton
				button.LabelFunc = func() string { return locales.StateChangeShow(cx) }
				button.OnPress = func(core.PressEvent) { a.openStateChange(msgFn()) }
				button.Style.Cursor = core.CursorPointer
				button.Style.CornerRadius = kit.Pt(cx, 8)
				button.Style.Hover = &core.Style{Background: theme.ColorHover}
				return button
			},
			Else: func(*core.Scope) core.Node { return rowNode },
		}
	}
	return core.Show{
		When: func() bool { return eventID() != "" },
		Else: func(*core.Scope) core.Node { return trigger },
		Then: func(dCx *core.Scope) core.Node {
			return a.adwContextMenu(
				core.Style{Width: core.Pct(100)},
				nil,
				trigger,
				a.adwContextMenuItemFunc(lucide.Copy, func() string { return locales.MsgCopyText(dCx) }, func() {
					cur := msgFn()
					if cur == nil {
						return
					}
					if txt := format.StatusPlainText(locales.For(dCx), cur); txt != "" {
						dCx.SetClipboard(txt)
						a.showToast(locales.MsgCopiedMessage(dCx))
					}
				}),
				core.Show{
					When: func() bool {
						cur := msgFn()
						if cur == nil || cur.EventID == "" {
							return false
						}
						rid := cur.RoomID
						if rid == "" {
							rid = roomIDFn()
						}
						return a.matrix.MessageLink(rid, cur.EventID, cur.Sender) != ""
					},
					Then: func(menuCx *core.Scope) core.Node {
						return a.adwContextMenuItemFunc(lucide.Link, func() string { return locales.MsgCopyMessageLink(menuCx) }, func() {
							cur := msgFn()
							if cur == nil || cur.EventID == "" {
								return
							}
							rid := cur.RoomID
							if rid == "" {
								rid = roomIDFn()
							}
							if link := a.matrix.MessageLink(rid, cur.EventID, cur.Sender); link != "" {
								menuCx.SetClipboard(link)
								a.showToast(locales.MsgCopiedMessageLink(menuCx))
							}
						})
					},
				},
				core.Show{
					When: func() bool {
						cur := msgFn()
						return a.canShowProperties() && cur != nil && cur.EventID != ""
					},
					Then: func(menuCx *core.Scope) core.Node {
						return a.adwContextMenuItemFunc(lucide.Info, func() string { return locales.MsgProperties(menuCx) }, func() {
							cur := msgFn()
							if cur == nil || cur.EventID == "" {
								return
							}
							target := *cur
							if target.RoomID == "" {
								target.RoomID = roomIDFn()
							}
							a.openMessageProperties(&target)
						})
					},
				},
			)
		},
	}
}

func (a *App) statusGroupRow(cx *core.Scope, row *messageRowContent, toggle func(id.EventID)) core.Node {
	snapAt := row.snapshot
	actorsFn := func() []statusGroupActor {
		actors := snapAt().GroupActors
		withAccountStore(a, func(st *state.Store) {
			if ignored := st.Account.IgnoredUsers; len(ignored) > 0 {
				actors = slices.DeleteFunc(slices.Clone(actors), func(actor statusGroupActor) bool { return slices.Contains(ignored, actor.UserID) })
			}
		})
		return actors
	}
	summaryTextFn := func() string {
		snap := snapAt()
		switch snap.GroupDeleted {
		case 0:
			return locales.MsgRoomUpdates(cx, snap.GroupCount)
		case snap.GroupCount:
			return locales.MsgDeletedCount(cx, snap.GroupDeleted)
		default:
			return locales.MsgRoomUpdatesAndDeletions(cx, snap.GroupCount-snap.GroupDeleted, snap.GroupDeleted)
		}
	}
	avatarStack := func(stackCx *core.Scope) core.Node {
		return core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: core.NoShrink},
			Children: []core.Node{
				core.Each(actorsFn, func(ac statusGroupActor) id.UserID { return ac.UserID }, func(itemCx *core.Scope, item func() statusGroupActor, idxFn func() int) core.Node {
					return core.View{
						StyleFunc: func() core.Style {
							p := a.roles()
							marginLeft := core.Points(0)
							if idxFn() > 0 {
								marginLeft = kit.Pt(itemCx, -4)
							}
							return core.Style{
								Width:        core.Pt(kit.Pt(itemCx, 17)),
								Height:       core.Pt(kit.Pt(itemCx, 17)),
								CornerRadius: kit.Pt(itemCx, 999),
								BorderWidth:  kit.Pt(itemCx, 1.5),
								BorderColor:  p.Fill,
								Margin:       core.Edges{Left: marginLeft},
								Overflow:     core.Hidden,
							}
						},
						Children: []core.Node{
							a.adwAvatar(
								itemCx,
								func() id.ContentURIString { return item().AvatarMXC },
								func() string { return item().Abbr },
								func() int { return item().ColorIndex },
								kit.Pt(itemCx, 14), kit.Pt(itemCx, 999), kit.Pt(itemCx, 8.5),
							),
						},
					}
				}),
			},
		}
	}
	hairline := func() core.Node {
		return core.View{
			Style: core.Style{
				Height:     core.Pt(1),
				FlexGrow:   1,
				MaxWidth:   core.Pt(kit.Pt(cx, 72)),
				Background: theme.ColorFillStrong,
				Opacity:    core.Alpha(0.7),
			},
		}
	}

	return core.View{
		TestID: "status-group-row",
		Style: core.Style{
			Direction:      core.Row,
			Gap:            kit.Pt(cx, 10),
			Width:          core.Pct(100),
			Padding:        core.Edges{Left: kit.Pt(cx, 24), Right: kit.Pt(cx, 24), Top: kit.Pt(cx, 6), Bottom: kit.Pt(cx, 6)},
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			hairline(),
			core.View{
				TestIDFunc: func() string {
					if snapAt().Expanded {
						return "status-group-collapse"
					}
					return "status-group-toggle"
				},
				Role: core.RoleButton,
				LabelFunc: func() string {
					if snapAt().Expanded {
						return locales.MsgCollapseRoomUpdates(cx, summaryTextFn())
					}
					return locales.MsgExpandRoomUpdates(cx, summaryTextFn())
				},
				OnPress: func(core.PressEvent) {
					if toggle != nil {
						toggle(snapAt().GroupFirst)
					}
				},
				Style: core.Style{
					Direction:    core.Row,
					AlignItems:   core.AlignCenter,
					Gap:          kit.Pt(cx, 6),
					Padding:      kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 4)),
					CornerRadius: kit.Pt(cx, 999),
					Background:   theme.ColorFill,
					Cursor:       core.CursorPointer,
					Hover:        &core.Style{Background: theme.ColorFillStrong},
					FlexShrink:   core.Shrink(1),
					MinWidth:     core.Pt(0),
				},
				Children: []core.Node{
					avatarStack(cx),
					core.Text{ContentFunc: summaryTextFn, StyleFunc: func() core.Style {
						return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12.5)), Color: a.roles().TextMuted, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), TextAlign: core.TextAlignCenter}
					}},
					core.Icon{SVGFunc: func() *core.SVG {
						if snapAt().Expanded {
							return lucide.ChevronUp()
						}
						return lucide.ChevronDown()
					}, StyleFunc: func() core.Style {
						return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12)), Color: a.roles().TextMuted, FlexShrink: core.NoShrink}
					}},
				},
			},
			hairline(),
			core.Show{When: func() bool { return len(snapAt().GroupReceipts) > 0 }, Then: func(cx *core.Scope) core.Node { return a.messageReadReceipts(cx, row, nil) }},
		},
	}
}

// unreadDividerRow marks where the room's unread messages began.
func (a *App) unreadDividerRow(cx *core.Scope) core.Node {
	rule := func() core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(1), Background: theme.ColorAccent}}
	}
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pt(a.chatTextPt(kit.Pt(cx, chatUnreadDividerHeight))),
				Padding:    kit.EdgesXY(kit.Pt(cx, 12), 0),
				Direction:  core.Row,
				AlignItems: core.AlignCenter,
				Gap:        kit.Pt(cx, 8),
			}
		},
		Children: []core.Node{
			rule(),
			core.Text{
				ContentFunc: func() string { return locales.ChatUnreadDivider(cx) },
				MaxLines:    1,
				StyleFunc: func() core.Style {
					return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12)), FontWeight: core.FontWeightBold, Color: a.roles().Accent}
				},
			},
			rule(),
		},
	}
}

func (a *App) statusMessageRow(cx *core.Scope, kind chatRowPoolKind, snapAt func() chatRowSnapshot, displayOnly bool) core.Node {
	msgFn := func() *state.Message {
		return snapAt().Msg
	}
	roomIDFn := func() id.RoomID {
		if cur := msgFn(); cur != nil && cur.RoomID != "" {
			return cur.RoomID
		}
		return a.selectedRoom.Get()
	}
	return core.View{
		StyleFunc: func() core.Style {
			st := core.Style{Width: core.Pct(100), Padding: core.Edges{Left: kit.Pt(cx, 12), Right: kit.Pt(cx, 12), Top: 1, Bottom: 1}}
			if m := msgFn(); !displayOnly && m != nil && m.EventID != "" && a.highlightedEvent != nil && a.highlightedEvent.Get() == m.EventID {
				st.Background = a.roles().Active
			}
			return st
		},
		Children: []core.Node{
			a.statusLineNode(cx, kind, msgFn, roomIDFn, displayOnly),
		},
	}
}

func (a *App) ignoredMessageRow(cx *core.Scope, snapAt func() chatRowSnapshot) core.Node {
	tip := a.tooltipFunc(func() string {
		m := snapAt().Msg
		if m == nil || m.Timestamp.IsZero() {
			return ""
		}
		return locales.DateTimeFull(cx, m.Timestamp.Local())
	})
	return core.View{
		TestID:  "ignored-message-row",
		Tooltip: tip,
		Style: core.Style{
			Width:          core.Pct(100),
			Padding:        core.Edges{Left: kit.Pt(cx, 24), Right: kit.Pt(cx, 24), Top: kit.Pt(cx, 5), Bottom: kit.Pt(cx, 5)},
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					MaxWidth:       core.Pct(100),
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Gap:            kit.Pt(cx, 6),
				},
				Children: []core.Node{
					core.Icon{
						SVG: lucide.EyeOff(),
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize:   a.chatTextPt(kit.Pt(cx, 13)),
								Color:      a.roles().TextSubtle,
								FlexShrink: core.NoShrink,
							}
						},
					},
					core.Text{
						ContentFunc: func() string { return locales.MsgIgnored(cx) },
						StyleFunc: func() core.Style {
							return core.Style{
								FlexShrink: core.Shrink(1),
								MinWidth:   core.Pt(0),
								FontSize:   a.chatTextPt(kit.Pt(cx, 12.5)),
								LineHeight: a.chatTextPt(kit.Pt(cx, 20)),
								FontStyle:  core.FontStyleItalic,
								Color:      a.roles().TextSubtle,
								TextAlign:  core.TextAlignCenter,
							}
						},
					},
				},
			},
		},
	}
}

// dayDividerRow separates days in the timeline in the unread divider's style,
// in neutral colors: solid rules around the day named as the date pill names
// it (Today, Yesterday, or the date).
func (a *App) dayDividerRow(cx *core.Scope, dayUnix func() int64) core.Node {
	rule := func() core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(1), Background: theme.ColorFillStrong}}
	}
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pt(a.chatTextPt(kit.Pt(cx, chatDayDividerHeight))),
				Padding:    kit.EdgesXY(kit.Pt(cx, 12), 0),
				Direction:  core.Row,
				AlignItems: core.AlignCenter,
				Gap:        kit.Pt(cx, 8),
			}
		},
		Children: []core.Node{
			rule(),
			core.Text{
				ContentFunc: func() string {
					day := time.Unix(dayUnix(), 0).In(cx.WallTime().Location())
					return formatDayPill(locales.For(cx), day, cx.WallTime())
				},
				MaxLines: 1,
				StyleFunc: func() core.Style {
					return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12)), FontWeight: core.FontWeightBold, Color: a.roles().TextMuted}
				},
			},
			rule(),
		},
	}
}
