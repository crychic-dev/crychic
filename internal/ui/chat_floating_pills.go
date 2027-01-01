// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/uiprof"
)

const (
	maxNewMsgAvatars  = 6
	maxMentionAvatars = 4
)

type newMsgSender struct {
	UserID     id.UserID
	Abbr       string
	AvatarMXC  id.ContentURIString
	ColorIndex int
}

func makeNewMsgSender(userID id.UserID, name, abbr string, avatarMXC id.ContentURIString, colorIdx int) newMsgSender {
	if colorIdx == 0 && name == "" && abbr == "" {
		colorIdx = state.ColorIndexFor(string(userID))
	}
	if abbr == "" {
		label := name
		if label == "" {
			label = string(userID)
		}
		abbr = state.AbbrFor(label)
	}
	return newMsgSender{
		UserID:     userID,
		Abbr:       abbr,
		AvatarMXC:  avatarMXC,
		ColorIndex: colorIdx,
	}
}

func unreadMentionSenders(mentions []state.UnreadMention, limit int) []newMsgSender {
	if len(mentions) == 0 || limit <= 0 {
		return nil
	}
	seen := make(map[id.UserID]struct{}, min(len(mentions), limit))
	out := make([]newMsgSender, 0, min(len(mentions), limit))
	for _, m := range mentions {
		if m.Sender == "" {
			continue
		}
		if _, dup := seen[m.Sender]; dup {
			continue
		}
		seen[m.Sender] = struct{}{}
		out = append(out, makeNewMsgSender(m.Sender, m.SenderName, m.SenderAbbr, m.SenderAvatarMXC, m.SenderColorIdx))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func recentUnreadSenders(msgs []*state.Message, lastReadIdx int, selfID id.UserID, limit int) []newMsgSender {
	if len(msgs) == 0 || limit <= 0 {
		return nil
	}
	start := max(lastReadIdx+1, 0)
	if start >= len(msgs) {
		return nil
	}
	seen := make(map[id.UserID]struct{}, limit)
	out := make([]newMsgSender, 0, limit)
	for i := len(msgs) - 1; i >= start && len(out) < limit; i-- {
		m := msgs[i]
		if m == nil || m.IsPending || m.Sender == "" || (selfID != "" && m.Sender == selfID) {
			continue
		}
		if _, dup := seen[m.Sender]; dup {
			continue
		}
		seen[m.Sender] = struct{}{}
		out = append(out, makeNewMsgSender(m.Sender, m.SenderName, m.SenderAbbr, m.SenderAvatarMXC, m.SenderColorIdx))
	}
	return out
}

type unreadPresentation struct {
	count          int
	senders        []newMsgSender
	mentions       []state.UnreadMention
	mentionSenders []newMsgSender
}

func (a *App) chatUnreadPresentation(cx *core.Scope, currentRoom func() state.Room) func() unreadPresentation {
	return core.NewMemoFunc(cx, func() unreadPresentation {
		_ = currentRoom().UnreadMainMessages
		rid := a.selectedRoom.Get()
		if rid == "" {
			return unreadPresentation{}
		}
		preview := a.previewFor(rid) != nil
		return readActiveTimeline(a, func(st *state.Store) unreadPresentation {
			count, lastRead := st.UnreadCountAfterReadLocked(rid)
			out := unreadPresentation{count: count}
			if count > 0 {
				out.senders = recentUnreadSenders(st.Timelines[rid], lastRead, st.Account.UserID, maxNewMsgAvatars)
			}
			if !preview {
				out.mentions = st.UnreadMentionsLocked(rid)
				out.mentionSenders = unreadMentionSenders(out.mentions, maxMentionAvatars)
			}
			return out
		})
	}, func(prev, next unreadPresentation) bool {
		return prev.count == next.count &&
			slices.Equal(prev.senders, next.senders) &&
			slices.Equal(prev.mentions, next.mentions) &&
			slices.Equal(prev.mentionSenders, next.mentionSenders)
	}).Get
}

func (a *App) jumpToNextUnreadMention(rid id.RoomID, mentions []state.UnreadMention) {
	if rid == "" || len(mentions) == 0 {
		return
	}
	targetIdx := 0
	if a.mentionCursorRoom == rid && a.mentionCursorID != "" {
		for i, m := range mentions {
			if m.EventID == a.mentionCursorID {
				targetIdx = (i + 1) % len(mentions)
				break
			}
		}
	}
	target := mentions[targetIdx]
	a.mentionCursorRoom = rid
	a.mentionCursorID = target.EventID
	a.prof.Record(uiprof.ActorUser, "user.click_mentions_pill", string(rid), map[string]any{
		"event_id":    string(target.EventID),
		"thread_root": string(target.ThreadRoot),
		"unread":      len(mentions),
	})
	if target.ThreadRoot != "" {
		a.openThread(rid, target.ThreadRoot)
		a.highlightMessage(target.EventID)
		return
	}
	a.chatView.JumpToMessageWithSource(rid, target.EventID, "", jumpSourceMention)
}

func (a *App) chatPillAvatarStack(testID string, senders func() []newMsgSender, maxAvatars int, ringColor func() core.Color) core.Node {
	return core.View{
		TestID: testID,
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
		},
		Children: []core.Node{
			core.Each(senders, func(s newMsgSender) id.UserID { return s.UserID }, func(itemCx *core.Scope, item func() newMsgSender, idxFn func() int) core.Node {
				return core.View{
					StyleFunc: func() core.Style {
						idx := idxFn()
						marginLeft := core.Points(0)
						if idx > 0 {
							marginLeft = kit.Pt(itemCx, -10)
						}
						return core.Style{
							Position:     core.Relative,
							ZIndex:       maxAvatars - idx,
							Width:        core.Pt(kit.Pt(itemCx, 23)),
							Height:       core.Pt(kit.Pt(itemCx, 23)),
							CornerRadius: kit.Pt(itemCx, 999),
							BorderWidth:  kit.Pt(itemCx, 1.5),
							BorderColor:  ringColor(),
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
							kit.Pt(itemCx, 20), kit.Pt(itemCx, 999), kit.Pt(itemCx, 10),
						),
					},
				}
			}),
		},
	}
}

type chatPillTone uint8

const (
	chatPillNeutral chatPillTone = iota
	chatPillTonal
	chatPillAccent
)

type chatPillColors struct {
	bg, hover, active core.Color
	icon, text        core.Color
	weight            core.FontWeight
}

func (t chatPillTone) colors(p theme.Roles) chatPillColors {
	switch t {
	case chatPillAccent:
		return chatPillColors{
			bg: p.Accent, hover: p.AccentHover, active: p.AccentPressed,
			icon: p.OnAccent, text: p.OnAccent, weight: core.FontWeightBold,
		}
	case chatPillTonal:
		return chatPillColors{
			bg: p.Tonal, hover: p.Hover.Over(p.Tonal), active: p.Active.Over(p.Tonal),
			icon: p.OnTonal, text: p.OnTonal, weight: core.FontWeightSemibold,
		}
	default:
		return chatPillColors{
			bg: p.Popover, hover: p.Fill, active: p.FillStrong,
			icon: p.TextSecondary, text: p.Text, weight: core.FontWeightSemibold,
		}
	}
}

func (a *App) chatJumpPillStyle(cx *core.Scope, animated *core.AnimatedStyle, tone chatPillTone) core.Style {
	p := a.roles()
	c := tone.colors(p)
	st := core.Style{
		Height:         core.Pt(kit.Pt(cx, 36)),
		Padding:        kit.EdgesXY(kit.Pt(cx, 13), 0),
		CornerRadius:   kit.Pt(cx, 999),
		Direction:      core.Row,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Cursor:         core.CursorPointer,
		Background:     c.bg,
		Hover:          &core.Style{Background: c.hover},
		Active:         &core.Style{Background: c.active},
		Shadows:        []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 4)}, Blur: kit.Pt(cx, 14), Color: p.Shadow}},
		Animated:       animated,
	}
	if tone == chatPillNeutral {
		st.BorderWidth, st.BorderColor = 1, p.Border
		return a.floatingNavigationStyle(cx, st)
	}
	return st
}

// retainWhilePresent memoizes read while cx is present (and keep returns true),
// freezing the last good snapshot so exit animations never flash empty or fallback chrome.
func retainWhilePresent[T any](cx *core.Scope, read func() T, keep func(T) bool, eq func(T, T) bool) func() T {
	last := core.Untracked(cx, read)
	return core.NewMemoFunc(cx, func() T {
		if cx.Present() {
			if cur := read(); keep == nil || keep(cur) {
				last = cur
			}
		}
		return last
	}, eq).Get
}

func (a *App) chatNewMessagesPill(cx *core.Scope, isFocused func() bool, unread func() unreadPresentation, newMessagesNotify func() bool) core.Node {
	showUnreadMode := func() bool { return unread().count > 0 && !a.chatView.HasJumpedToUnread() }
	hasMentions := func() bool { return len(unread().mentions) > 0 }
	bottomTone := func() chatPillTone {
		if !showUnreadMode() || hasMentions() {
			return chatPillNeutral
		}
		if newMessagesNotify() {
			return chatPillAccent
		}
		return chatPillTonal
	}
	pillsSuppressed := func() bool { return a.hasComposerTarget() && cx.Env().KeyboardHeight() > 0 }
	showBack := func() bool { return !pillsSuppressed() && a.chatView.CanJumpBack() }
	showMentions := func() bool { return !pillsSuppressed() && hasMentions() }
	showBottom := func() bool {
		return !pillsSuppressed() && (isFocused() || showUnreadMode() || a.chatView.IsAwayFromBottom())
	}

	return core.View{
		StyleFunc: func() core.Style {
			bottom := kit.Pt(cx, 12)
			if !a.isSelectedRoomReadOnly() {
				bottom = kit.Pt(cx, 12+chatTypingStripHeight)
			}
			return core.Style{
				Position:       core.Absolute,
				Left:           core.Pt(0),
				Right:          core.Pt(0),
				Bottom:         core.Pt(bottom),
				ZIndex:         10,
				Direction:      core.Row,
				JustifyContent: core.JustifyCenter,
				AlignItems:     core.AlignCenter,
				Gap:            kit.Pt(cx, 8),
				PointerEvents:  core.PointerEventsBoxNone,
			}
		},
		Children: []core.Node{
			animatedPresence(cx, showBack, floatingPillMotion(), func(backCx *core.Scope, animated *core.AnimatedStyle) core.Node {
				backTooltip := func() string { return formatJumpBackTooltip(locales.For(cx), a.chatView.JumpBackTop()) }
				return core.View{
					TestID:      "chat-jump-back-pill",
					InertFunc:   func() bool { return !backCx.Present() },
					LabelFunc:   backTooltip,
					Tooltip:     a.tooltipFunc(backTooltip),
					OnPress:     func(core.PressEvent) { a.chatView.JumpBack() },
					OnLongPress: func(core.PressEvent) {},
					StyleFunc: func() core.Style {
						st := a.chatJumpPillStyle(backCx, animated, chatPillNeutral)
						st.Gap = kit.Pt(backCx, 7)
						st.Transition = kit.TransitionBg()
						return st
					},
					Children: []core.Node{
						core.Icon{SVG: lucide.CornerUpLeft(), Style: core.Style{FontSize: kit.Pt(backCx, 14), Color: theme.ColorTextSecondary}},
						core.Text{
							ContentFunc: func() string { return locales.ChatJumpBack(cx) },
							MaxLines:    1,
							Style:       core.Style{FontSize: kit.Pt(backCx, 13), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
						},
					},
				}
			}),
			animatedPresence(cx, showMentions, floatingPillMotion(), func(mentionCx *core.Scope, animated *core.AnimatedStyle) core.Node {
				type mentionSnapshot struct {
					count   int
					senders []newMsgSender
				}
				snap := retainWhilePresent(mentionCx,
					func() mentionSnapshot {
						u := unread()
						return mentionSnapshot{count: len(u.mentions), senders: u.mentionSenders}
					},
					func(s mentionSnapshot) bool { return s.count > 0 },
					func(a, b mentionSnapshot) bool { return a.count == b.count && slices.Equal(a.senders, b.senders) },
				)
				mentionTooltip := func() string { return locales.ChatJumpToMention(cx, snap().count) }
				return core.View{
					TestID:    "chat-mentions-pill",
					InertFunc: func() bool { return !mentionCx.Present() },
					LabelFunc: mentionTooltip,
					Tooltip:   a.tooltipFunc(mentionTooltip),
					OnPress: func(core.PressEvent) {
						if rid := a.selectedRoom.Get(); rid != "" {
							a.jumpToNextUnreadMention(rid, unread().mentions)
						}
					},
					OnLongPress: func(core.PressEvent) {},
					StyleFunc: func() core.Style {
						st := a.chatJumpPillStyle(mentionCx, animated, chatPillAccent)
						st.Gap = kit.Pt(mentionCx, 7)
						st.Transition = kit.TransitionBg()
						return st
					},
					Children: []core.Node{
						core.Icon{SVG: lucide.AtSign(), Style: core.Style{FontSize: kit.Pt(mentionCx, 14), Color: theme.ColorOnAccent}},
						core.Show{
							When: func() bool { return len(snap().senders) > 0 },
							Then: func(*core.Scope) core.Node {
								return a.chatPillAvatarStack("", func() []newMsgSender { return snap().senders }, maxMentionAvatars, func() core.Color { return a.roles().Accent })
							},
						},
						core.Show{
							When: func() bool { s := snap(); return s.count > len(s.senders) },
							Then: func(*core.Scope) core.Node {
								return core.Text{
									TestID:      "chat-mentions-pill-count",
									ContentFunc: func() string { return strconv.Itoa(snap().count) },
									MaxLines:    1,
									Style:       core.Style{FontSize: kit.Pt(mentionCx, 13), FontWeight: core.FontWeightBold, Color: theme.ColorOnAccent},
								}
							},
						},
					},
				}
			}),
			animatedPresence(cx, showBottom, floatingPillMotion(), func(bottomCx *core.Scope, animated *core.AnimatedStyle) core.Node {
				type bottomPillSnapshot struct {
					tone       chatPillTone
					unreadMode bool
					isFocused  bool
					count      int
					senders    []newMsgSender
				}
				snap := retainWhilePresent(bottomCx,
					func() bottomPillSnapshot {
						u := unread()
						return bottomPillSnapshot{
							tone:       bottomTone(),
							unreadMode: showUnreadMode(),
							isFocused:  isFocused(),
							count:      u.count,
							senders:    u.senders,
						}
					},
					func(bottomPillSnapshot) bool { return showBottom() },
					func(a, b bottomPillSnapshot) bool {
						return a.tone == b.tone && a.unreadMode == b.unreadMode && a.isFocused == b.isFocused &&
							a.count == b.count && slices.Equal(a.senders, b.senders)
					},
				)
				bottomLabel := func() string {
					s := snap()
					if s.unreadMode {
						return locales.ChatJumpToUnread(cx)
					}
					if s.isFocused {
						return locales.ChatJumpToLatest(cx)
					}
					return locales.ChatGoToBottom(cx)
				}
				return core.View{
					TestID:    "chat-new-messages-pill",
					InertFunc: func() bool { return !bottomCx.Present() },
					LabelFunc: bottomLabel,
					Tooltip:   a.tooltipFunc(bottomLabel),
					OnPress: func(core.PressEvent) {
						if rid := a.selectedRoom.Get(); rid != "" {
							a.prof.Record(uiprof.ActorUser, "user.click_new_messages_pill", string(rid), map[string]any{
								"unread": unread().count,
							})
							if showUnreadMode() {
								a.chatView.JumpToFirstUnread(cx, rid, true)
							} else {
								a.chatView.ScrollToBottomAndMarkRead(cx, rid, true)
							}
						}
					},
					OnLongPress: func(core.PressEvent) {},
					StyleFunc: func() core.Style {
						st := a.chatJumpPillStyle(bottomCx, animated, snap().tone)
						st.Gap = kit.Pt(bottomCx, 8)
						st.Transition = kit.TransitionFloatingPill()
						return st
					},
					Children: []core.Node{
						core.Icon{
							SVG: lucide.ArrowDown(),
							StyleFunc: func() core.Style {
								return core.Style{
									FontSize: kit.Pt(bottomCx, 14),
									Color:    snap().tone.colors(a.roles()).icon,
								}
							},
						},
						core.Show{
							When: func() bool { s := snap(); return s.tone != chatPillNeutral && len(s.senders) > 0 },
							Then: func(*core.Scope) core.Node {
								return a.chatPillAvatarStack(
									"chat-new-messages-avatars",
									func() []newMsgSender { return snap().senders },
									maxNewMsgAvatars,
									func() core.Color { return snap().tone.colors(a.roles()).bg },
								)
							},
						},
						core.Text{
							ContentFunc: func() string {
								s := snap()
								if s.unreadMode {
									return locales.ChatNewMessages(cx, s.count)
								}
								if s.isFocused {
									return locales.ChatJumpToLatest(cx)
								}
								return locales.ChatGoToBottom(cx)
							},
							MaxLines: 1,
							StyleFunc: func() core.Style {
								c := snap().tone.colors(a.roles())
								return core.Style{
									FontSize:   kit.Pt(bottomCx, 13),
									FontWeight: c.weight,
									Color:      c.text,
								}
							},
						},
					},
				}
			}),
		},
	}
}

func (a *App) chatTypingStripOverlay(cx *core.Scope, typingText func() string) core.Node {
	readOnly := core.NewMemo(cx, a.isSelectedRoomReadOnly)
	show := func() bool { return typingText() != "" && !readOnly.Get() }
	return animatedPresence(cx, show, typingStripMotion(), func(stripCx *core.Scope, animated *core.AnimatedStyle) core.Node {
		return a.chatTypingStrip(stripCx, animated, typingText)
	})
}

func (a *App) chatTypingStrip(cx *core.Scope, animated *core.AnimatedStyle, typingText func() string) core.Node {
	// Overlaid at the bottom of chatTimeline only while someone is typing, so
	// the reserved band stays transparent and click-through when idle with zero
	// layout shift when typing state toggles.
	shownText := retainWhilePresent(cx, typingText, func(s string) bool { return s != "" }, func(a, b string) bool { return a == b })
	dots := make([]core.Node, 3)
	for i := range dots {
		delay := time.Duration(i) * 180 * time.Millisecond
		dots[i] = core.View{
			Style: core.Style{
				Width:        core.Pt(kit.Pt(cx, 4)),
				Height:       core.Pt(kit.Pt(cx, 4)),
				CornerRadius: kit.Pt(cx, 999),
				Background:   theme.ColorTextMuted,
				Animation: core.KeyframeAnimation{
					Keyframes: typingDotKeyframes,
					Duration:  1200 * time.Millisecond,
					Delay:     delay,
					FrameRate: kit.MotionPulseFPS,
					Fill:      core.FillBackwards,
				},
			},
		}
	}
	return core.View{
		TestID:    "chat-typing-strip",
		InertFunc: func() bool { return !cx.Present() },
		StyleFunc: func() core.Style {
			side := a.chatComposerSideInset() + kit.Pt(cx, 4)
			return core.Style{
				Position:   core.Absolute,
				Left:       core.Pt(0),
				Right:      core.Pt(0),
				Bottom:     core.Pt(0),
				Height:     core.Pt(kit.Pt(cx, chatTypingStripHeight)),
				ZIndex:     9,
				Background: a.roles().View,
				Direction:  core.Row,
				AlignItems: core.AlignCenter,
				Gap:        kit.Pt(cx, 6),
				Padding:    core.Edges{Left: side, Right: side},
				Animated:   animated,
			}
		},
		Children: []core.Node{
			core.View{
				TestID: "chat-typing-dots",
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        kit.Pt(cx, 2.5),
					FlexShrink: core.NoShrink,
				},
				Children: dots,
			},
			core.Text{
				ContentFunc: shownText,
				MaxLines:    1,
				Style: core.Style{
					FlexShrink: core.Shrink(1),
					FontSize:   kit.Pt(cx, 12),
					Color:      theme.ColorTextMuted,
				},
			},
		},
	}
}
