// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/mediaview"
)

// emoteCandidateLabels names each candidate by its pack, adding the pack's
// room where two candidates come from packs with the same name.
func emoteCandidateLabels(msgs locales.Messages, cands []mxmodel.EmoteCandidate) []string {
	names := make(map[string]int, len(cands))
	for _, c := range cands {
		if c.Unicode == "" {
			names[c.PackName]++
		}
	}
	labels := make([]string, len(cands))
	for i, c := range cands {
		if c.Unicode != "" {
			continue
		}
		labels[i] = c.PackName
		if names[c.PackName] > 1 && c.RoomName != "" && c.RoomName != c.PackName {
			labels[i] = msgs.ChatEmotePackRoom(c.PackName, c.RoomName)
		}
	}
	return labels
}

type emoteChoiceItem struct {
	cand  mxmodel.EmoteCandidate
	label string
}

// composerEmoteChoiceBar sits above the input while a send waits for the
// user to pick which image an ambiguous :shortcode: means.
func (a *App) composerEmoteChoiceBar(cx *core.Scope, cs *composerState) core.Node {
	return core.Show{
		When: func() bool { return cs.emoteChoice.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			items := core.NewMemoFunc(cx, func() []emoteChoiceItem {
				pending := cs.emoteChoice.Get()
				if pending == nil {
					return nil
				}
				labels := emoteCandidateLabels(locales.For(cx), pending.choice.Candidates)
				emojiLabel := locales.PickerTabEmoji(cx)
				out := make([]emoteChoiceItem, len(labels))
				for i, c := range pending.choice.Candidates {
					label := labels[i]
					if c.Unicode != "" {
						label = emojiLabel
					}
					out[i] = emoteChoiceItem{cand: c, label: label}
				}
				return out
			}, nil)
			return core.View{
				TestID: "composer-emote-choice",
				Style: core.Style{
					Direction:   core.Column,
					Gap:         kit.Pt(cx, 6),
					Padding:     kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 7)),
					Background:  theme.ColorSidebar,
					Borders:     core.Edges{Bottom: 1},
					BorderColor: theme.ColorHairline,
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.CircleAlert(),
								Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextMuted, FlexShrink: core.NoShrink},
							},
							core.Text{
								ContentFunc: func() string {
									if pending := cs.emoteChoice.Get(); pending != nil {
										return locales.ChatEmoteChoiceTitle(cx, pending.choice.Token)
									}
									return ""
								},
								Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 12.5), Color: theme.ColorText},
							},
							core.View{
								Style: core.Style{
									Direction:  core.Row,
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(cx, 4),
									FlexShrink: core.NoShrink,
								},
								Children: []core.Node{
									core.View{
										LabelFunc: func() string { return locales.ChatEmoteChoiceSendPlain(cx) },
										Role:      core.RoleButton,
										TestID:    "composer-emote-choice-plain",
										OnPress:   func(core.PressEvent) { a.sendEmoteChoiceAsPlainText(cx, cs) },
										Style: core.Style{
											Height:         core.Pt(kit.Pt(cx, 24)),
											Padding:        kit.EdgesXY(kit.Pt(cx, 8), 0),
											CornerRadius:   kit.Pt(cx, 6),
											AlignItems:     core.AlignCenter,
											JustifyContent: core.JustifyCenter,
											Cursor:         core.CursorPointer,
											Hover:          &core.Style{Background: theme.ColorHover},
										},
										Children: []core.Node{
											core.Text{
												ContentFunc: func() string { return locales.ChatEmoteChoiceSendPlain(cx) },
												Style: core.Style{
													FontSize:   kit.Pt(cx, 12),
													FontWeight: core.FontWeightMedium,
													Color:      theme.ColorTextSecondary,
												},
											},
										},
									},
									core.View{
										LabelFunc: func() string { return locales.ChatDismissWarning(cx) },
										Tooltip:   kit.Tooltip(func() string { return locales.ChatDismissWarning(cx) }),
										Role:      core.RoleButton,
										TestID:    "composer-emote-choice-dismiss",
										OnPress:   func(core.PressEvent) { cs.emoteChoice.Set(nil) },
										Style: core.Style{
											Width:          core.Pt(kit.Pt(cx, 24)),
											Height:         core.Pt(kit.Pt(cx, 24)),
											FlexShrink:     core.NoShrink,
											CornerRadius:   kit.Pt(cx, 999),
											AlignItems:     core.AlignCenter,
											JustifyContent: core.JustifyCenter,
											Cursor:         core.CursorPointer,
											Hover:          &core.Style{Background: theme.ColorHover},
										},
										Children: []core.Node{
											core.Icon{
												SVG:   lucide.X(),
												Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextMuted},
											},
										},
									},
								},
							},
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: kit.Pt(cx, 4)},
						Children: []core.Node{
							core.Each(items.Get, func(it emoteChoiceItem) string {
								if it.cand.Unicode != "" {
									return "unicode:" + it.cand.Unicode
								}
								return it.cand.Token
							}, func(cx *core.Scope, itemAt func() emoteChoiceItem, _ func() int) core.Node {
								return a.emoteChoiceButton(cx, cs, itemAt)
							}),
						},
					},
				},
			}
		},
	}
}

func (a *App) emoteChoiceButton(cx *core.Scope, cs *composerState, itemAt func() emoteChoiceItem) core.Node {
	image := a.mediaSource().Track(cx, func() mxmedia.Ref {
		c := itemAt().cand
		if c.Unicode != "" {
			return mxmedia.Ref{}
		}
		em := c.Emoji
		return mxmedia.Ref{MXC: em.URL, MIME: em.MIME, Use: mxmedia.Emoji, Size: kit.EmoteThumbEdge}
	}, nil)
	tooltip := func() string {
		c := itemAt().cand
		if c.Unicode != "" {
			if em, ok := base.EmojiByString(c.Unicode, cx.Env().Locale()); ok && em.Name != "" {
				return em.Name
			}
			return c.Unicode
		}
		return ":" + c.Token + ":"
	}
	return core.View{
		LabelFunc: func() string { return itemAt().label },
		Tooltip:   kit.Tooltip(tooltip),
		Role:      core.RoleButton,
		TestID:    "composer-emote-choice-option",
		OnPress:   func(core.PressEvent) { a.chooseEmote(cx, cs, itemAt().cand) },
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          kit.Pt(cx, 6),
			Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 4)),
			CornerRadius: kit.Pt(cx, 7),
			MinWidth:     core.Pt(0),
			Cursor:       core.CursorPointer,
			Hover:        &core.Style{Background: theme.ColorHover},
		},
		Children: []core.Node{
			core.Show{
				When: func() bool { return itemAt().cand.Unicode != "" },
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Width:          core.Pt(kit.Pt(cx, 24)),
							Height:         core.Pt(kit.Pt(cx, 24)),
							FlexShrink:     core.NoShrink,
							AlignItems:     core.AlignCenter,
							JustifyContent: core.JustifyCenter,
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return itemAt().cand.Unicode },
								Style:       core.Style{FontSize: kit.Pt(cx, 18), LineHeight: kit.Pt(cx, 22)},
							},
						},
					}
				},
				Else: func(*core.Scope) core.Node {
					return image.View(mediaview.Spec{
						Fit:    core.Contain,
						Style:  core.Style{Width: core.Pt(kit.Pt(cx, 24)), Height: core.Pt(kit.Pt(cx, 24)), FlexShrink: core.NoShrink},
						Failed: mediaview.FailedIcon(kit.Pt(cx, 14)),
						Placeholder: func(*core.Scope) core.Node {
							return core.Icon{
								SVG:   lucide.Image(),
								Style: core.Style{FontSize: kit.Pt(cx, 14), Color: theme.ColorTextMuted},
							}
						},
					})
				},
			},
			core.Text{
				ContentFunc: func() string { return itemAt().label },
				MaxLines:    1,
				Style:       core.Style{FontSize: kit.Pt(cx, 12.5), Color: theme.ColorText, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)},
			},
		},
	}
}
