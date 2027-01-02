// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/mediaview"
)

func (a *App) messageRowReactions(cx *core.Scope, row *messageRowContent) func() []state.Reaction {
	if !row.displayOnly {
		return a.rowReactions(cx, row.message).Get
	}
	return func() []state.Reaction {
		if m := row.message(); m != nil {
			return m.Reactions
		}
		return nil
	}
}

func (a *App) messageReactionPills(row *messageRowContent, reactions func() []state.Reaction, hasReactions, showTrailingMeta func() bool, buildReactionMeta func(*core.Scope) core.Node) core.Node {
	msgAt := row.message
	return core.Show{
		When: hasReactions,
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				TestID: "message-reactions-row",
				StyleFunc: func() core.Style {
					return core.Style{
						Direction:     core.Row,
						Wrap:          core.Wrap,
						AlignItems:    core.AlignCenter,
						Gap:           kit.Pt(cx, 6),
						Margin:        core.Edges{Top: kit.Pt(cx, 5)},
						Width:         core.Pct(100),
						MinWidth:      core.Pt(0),
						MaxWidth:      core.Pct(100),
						PointerEvents: row.pointerEvents(),
					}
				},
				Children: []core.Node{
					core.Each(reactions, func(r state.Reaction) string { return r.Key }, func(cx *core.Scope, item func() state.Reaction, _ func() int) core.Node {
						return a.messageReactionPill(cx, msgAt, item, row.displayOnly)
					}),
					core.Show{
						When: showTrailingMeta,
						Then: func(tcx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									FlexGrow:       1,
									FlexShrink:     core.NoShrink,
									Direction:      core.Row,
									JustifyContent: core.JustifyEnd,
									AlignItems:     core.AlignEnd,
									Padding:        core.Edges{Left: kit.Pt(tcx, trailingMetaGap)},
								},
								Children: []core.Node{buildReactionMeta(tcx)},
							}
						},
					},
				},
			}
		},
	}
}

func (a *App) messageReactionPill(cx *core.Scope, msgAt func() *state.Message, item func() state.Reaction, displayOnly bool) core.Node {
	const (
		customReactionMaxEdge = 64
		reactionPillMaxWidth  = core.Points(180)
	)
	isCustom := func() bool { return isMXCReactionKey(item().Key) }
	emoji := a.mediaSource().Track(cx, func() mxmedia.Ref {
		r := item()
		if !isMXCReactionKey(r.Key) {
			return mxmedia.Ref{}
		}
		return mxmedia.Ref{MXC: id.ContentURIString(r.Key), Use: mxmedia.Emoji, Size: customReactionMaxEdge}
	}, nil)

	reactionCount := core.Text{
		ContentFunc: func() string {
			return strconv.Itoa(item().Count)
		},
		MaxLines: 1,
		StyleFunc: func() core.Style {
			p := a.roles()
			c := p.TextSecondary
			if item().Reacted {
				c = p.OnAccentContainer
			}
			return core.Style{
				FlexShrink: core.NoShrink,
				FontSize:   a.chatTextPt(kit.Pt(cx, 12)),
				FontWeight: core.FontWeightSemibold,
				Color:      c,
			}
		},
	}

	pill := core.View{
		LabelFunc: func() string {
			r := item()
			if isMXCReactionKey(r.Key) {
				return locales.MsgCustomReactionCount(cx, strconv.Itoa(r.Count))
			}
			return locales.MsgReactionCount(cx, r.Key, strconv.Itoa(r.Count))
		},
		OnPress: func(core.PressEvent) {
			a.toggleMessageReaction(msgAt(), item().Key)
		},
		StyleFunc: func() core.Style {
			p := a.roles()
			bg, border := p.Card, p.Border
			if item().Reacted {
				bg, border = p.AccentContainer, p.Accent.Faded(0.32)
			}
			return core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          kit.Pt(cx, 4),
				Height:       core.Pt(reactionHeight(kit.Scale(cx), a.chatTextScaleFactor())),
				MinWidth:     core.Pt(0),
				MaxWidth:     core.Pt(kit.Pt(cx, reactionPillMaxWidth)),
				FlexShrink:   core.Shrink(1),
				Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 2)),
				CornerRadius: kit.Pt(cx, 999),
				Overflow:     core.Hidden,
				Background:   bg,
				BorderWidth:  1,
				BorderColor:  border,
				Hover:        &core.Style{Opacity: core.Alpha(0.88)},
				Transition:   kit.TransitionBgOpacity(),
			}
		},
		Children: []core.Node{
			core.Show{
				When: isCustom,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Width:          core.Pt(a.chatTextPt(kit.Pt(cx, 18))),
								Height:         core.Pt(a.chatTextPt(kit.Pt(cx, 18))),
								FlexShrink:     core.NoShrink,
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
							}
						},
						Children: []core.Node{
							emoji.View(mediaview.Spec{
								Fit:   core.Contain,
								Style: kit.FillBox,
								Loading: func(*core.Scope) core.Node {
									return nsui.Spinner{
										Size:      kit.Pt(cx, 12),
										LineWidth: kit.Pt(cx, 1.5),
										Tint:      func() core.Color { return a.roles().TextSubtle },
									}
								},
								Failed: mediaview.FailedIcon(kit.Pt(cx, 13)),
								Placeholder: func(*core.Scope) core.Node {
									return core.Icon{
										SVG: lucide.Image(),
										StyleFunc: func() core.Style {
											return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 13)), Color: a.roles().TextFaint}
										},
									}
								},
							}),
						},
					}
				},
			},
			core.Show{
				When: func() bool { return !isCustom() },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{
						ContentFunc: func() string {
							return formatReactionKeyText(item().Key)
						},
						MaxLines:      1,
						EllipsizeMode: core.EllipsizeTail,
						StyleFunc: func() core.Style {
							p := a.roles()
							c := p.TextSecondary
							if item().Reacted {
								c = p.OnAccentContainer
							}
							return core.Style{
								FlexShrink: core.Shrink(1),
								MinWidth:   core.Pt(0),
								FontSize:   a.chatTextPt(kit.Pt(cx, 12)),
								FontWeight: core.FontWeightSemibold,
								Color:      c,
							}
						},
					}
				},
			},
			core.Show{
				When: func() bool {
					m := msgAt()
					return !displayOnly && m != nil && a.messageOpRunning(reactionOp(m.EventID, item().Key))
				},
				Then: func(*core.Scope) core.Node {
					return nsui.Spinner{Size: kit.Pt(cx, 10), LineWidth: kit.Pt(cx, 1.5), Tint: func() core.Color { return a.roles().TextSecondary }}
				},
				Else: func(*core.Scope) core.Node { return reactionCount },
			},
		},
	}
	if displayOnly {
		pill.OnPress = nil
		return pill
	}
	return a.adwReactionPillContextMenu(cx, pill, msgAt, item)
}

func (a *App) messageReadReceipts(cx *core.Scope, row *messageRowContent, arrival *core.AnimatedStyle) core.Node {
	receipts := func() []state.Receipt {
		snap := row.snapshot()
		if snap.Msg != nil {
			return snap.Msg.Receipts
		}
		return snap.GroupReceipts
	}
	stack := a.inlineReadReceipts(cx, receipts, arrival)
	if row.displayOnly {
		return stack
	}
	return a.readReceiptsPopover(cx, row.message, receipts, stack)
}

func (a *App) messageThreadSummary(cx *core.Scope, row *messageRowContent) core.Node {
	threadAt := func() *state.ThreadSummary { return row.snapshot().Thread }
	if row.displayOnly {
		t := threadAt()
		if t == nil {
			return nil
		}
		return core.Text{Content: threadReplyCountText(cx, t), Style: core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12)), Color: theme.ColorTextMuted}}
	}
	unreadAt := func() state.UnreadCounts { return row.snapshot().ThreadUnread }
	return a.threadSummaryRow(cx, threadAt, unreadAt, row.message)
}
