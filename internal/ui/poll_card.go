// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/mobile"

	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

const (
	pollCardMaxWidth  = core.Points(360)
	pollCardPadX      = core.Points(12)
	pollCardPadY      = core.Points(10)
	pollCaptionHeight = core.Points(18)
	pollQuestionLine  = core.Points(20)
	pollHintHeight    = core.Points(18)
	pollAnswerLine    = core.Points(19)
	// pollAnswerChrome is an answer row's padding, the gap above its bar
	// and the bar itself; the bar keeps its space while results are hidden,
	// so showing them never moves the rows.
	pollAnswerChrome  = core.Points(6 + 6 + 5 + 4)
	pollAnswerGap     = core.Points(2)
	pollFooterHeight  = core.Points(30)
	pollAnswerMaxLine = 3
)

// pollResultsShown reports whether the counts of p may be shown to a user
// whose own choice is own: an undisclosed poll shows them only once it has
// ended, a disclosed one also once the user has voted.
func pollResultsShown(p *state.Poll, own []string) bool {
	return p.Ended || (p.Disclosed && len(own) > 0)
}

// nextPollSelection is the user's choice after pressing answerID, and false
// when the press changes nothing: pressing the picked answer of a
// single-choice poll keeps it, and a multiple-choice poll takes no more
// answers than it allows.
func nextPollSelection(p *state.Poll, own []string, answerID string) ([]string, bool) {
	picked := slices.Contains(own, answerID)
	if p.MaxSelections <= 1 {
		if picked && len(own) == 1 {
			return nil, false
		}
		return []string{answerID}, true
	}
	if picked {
		return slices.DeleteFunc(slices.Clone(own), func(s string) bool { return s == answerID }), true
	}
	if len(own) >= p.MaxSelections {
		return nil, false
	}
	return append(slices.Clone(own), answerID), true
}

// pollCardHeight estimates the poll card's height for a row width, so the
// timeline reserves it before the row is measured.
func pollCardHeight(windowScale float32, p *state.Poll, width core.Points, textScale float32) core.Points {
	inner := min(kit.ScalePt(pollCardMaxWidth, windowScale), max(kit.ScalePt(core.Points(180), windowScale), width-kit.ScalePt(96, windowScale))) - kit.ScalePt(2*pollCardPadX, windowScale)
	lines := func(text string, charWidth float64, extra core.Points, maxLines int) int {
		perLine := max(10, int(float64(inner-extra)/(charWidth*float64(textScale)*float64(windowScale))))
		n := max(1, (utf8.RuneCountInString(text)+perLine-1)/perLine)
		if maxLines > 0 {
			n = min(n, maxLines)
		}
		return n
	}
	h := kit.ScalePt(4+2+2*pollCardPadY, windowScale) + kit.TextPt(windowScale, pollCaptionHeight, textScale) + kit.ScalePt(4, windowScale)
	h += core.Points(lines(p.Question, 8, 0, 0)) * kit.TextPt(windowScale, pollQuestionLine, textScale)
	if p.MaxSelections > 1 {
		h += kit.TextPt(windowScale, pollHintHeight, textScale)
	}
	h += kit.ScalePt(6, windowScale)
	for _, answer := range p.Answers {
		h += core.Points(lines(answer.Text, 7.5, kit.ScalePt(18+10+16+40, windowScale), pollAnswerMaxLine))*kit.TextPt(windowScale, pollAnswerLine, textScale) + kit.ScalePt(pollAnswerChrome, windowScale) + kit.ScalePt(pollAnswerGap, windowScale)
	}
	return h + kit.TextPt(windowScale, pollFooterHeight, textScale)
}

// pollCard shows the poll of the message at msgAt: its question, answers to
// vote with, the counts once they may be seen, and a way to end it for whoever
// may.
func (a *App) pollCard(msgAt func() *state.Message) core.Node {
	return core.Show{
		When: func() bool { return isPollMessage(msgAt()) },
		Then: func(cx *core.Scope) core.Node {
			// optimistic holds the choice just sent until the recount lands.
			optimistic := core.NewSignalFunc[[]string](cx, nil, slices.Equal)
			sending := core.NewSignal(cx, false)
			poll := func() *state.Poll {
				if m := msgAt(); isPollMessage(m) {
					return m.Poll
				}
				return &state.Poll{}
			}
			own := func() []string {
				if o := optimistic.Get(); o != nil {
					return o
				}
				return poll().Own
			}
			voted := func(answerID string) bool { return slices.Contains(own(), answerID) }
			canVote := func() bool {
				a.observeRoomList()
				a.observeService()
				m := msgAt()
				return a.matrix != nil && isPollMessage(m) && !a.isReadOnlyRoom(m.RoomID) && !m.Poll.Ended && !m.IsPending &&
					m.EventID != "" && !strings.HasPrefix(string(m.EventID), "~")
			}
			canEnd := core.NewMemo(cx, func() bool {
				a.observeAccountState()
				return canVote() && a.canDeleteMessage(msgAt())
			})
			resultsShown := func() bool { return pollResultsShown(poll(), own()) }
			multiple := func() bool { return poll().MaxSelections > 1 }

			vote := func(answerID string) {
				m := msgAt()
				if !canVote() || sending.Get() {
					return
				}
				next, changed := nextPollSelection(m.Poll, own(), answerID)
				if !changed {
					return
				}
				mobile.PlayHaptic(cx, mobile.HapticSelection)
				if next == nil {
					next = []string{}
				}
				optimistic.Set(next)
				sending.Set(true)
				roomID, pollID := m.RoomID, m.EventID
				svc := a.matrix
				go func() {
					err := svc.VotePoll(context.Background(), roomID, pollID, next)
					cx.Post(func() {
						optimistic.Set(nil)
						sending.Set(false)
						if err != nil {
							a.showErrorToast(err, locales.MsgPollVoteFailed(cx, format.MatrixError(locales.For(cx), err)))
						}
					})
				}()
			}

			answerRow := func(cx *core.Scope, item func() state.PollAnswer, role core.Role) core.Node {
				isVoted := func() bool { return voted(item().ID) }
				highlighted := func() bool {
					if poll().Ended {
						return poll().Winning(item().ID)
					}
					return isVoted()
				}
				share := func() float64 {
					p := poll()
					if p.Voters == 0 {
						return 0
					}
					return float64(item().Votes) / float64(p.Voters)
				}
				return core.View{
					TestID:    "poll-answer",
					Role:      role,
					LabelFunc: func() string { return item().Text },
					Checked:   isVoted,
					Disabled:  func() bool { return !canVote() },
					OnPress:   func(core.PressEvent) { vote(item().ID) },
					StyleFunc: func() core.Style {
						p := a.roles()
						st := core.Style{
							Direction:    core.Row,
							AlignItems:   core.AlignStart,
							Gap:          kit.Pt(cx, 10),
							Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 6)),
							CornerRadius: kit.Pt(cx, 8),
							FocusVisible: &core.Style{OutlineWidth: kit.Pt(cx, 2), OutlineColor: p.Focus},
						}
						if canVote() {
							st.Cursor = core.CursorPointer
							st.Hover = &core.Style{Background: p.Hover}
						}
						return st
					},
					Children: []core.Node{
						a.pollIndicator(isVoted, multiple),
						core.View{
							Style: core.Style{Direction: core.Column, Gap: kit.Pt(cx, 5), FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
							Children: []core.Node{
								core.View{
									Style: core.Style{Direction: core.Row, Gap: kit.Pt(cx, 10), AlignItems: core.AlignStart},
									Children: []core.Node{
										core.Text{
											ContentFunc: func() string { return item().Text },
											MaxLines:    pollAnswerMaxLine,
											StyleFunc: func() core.Style {
												st := core.Style{
													FlexGrow:   1,
													FlexShrink: core.Shrink(1),
													FontSize:   a.chatTextPt(kit.Pt(cx, 13.5)),
													LineHeight: a.chatTextPt(kit.Pt(cx, pollAnswerLine)),
													Color:      a.roles().Text,
												}
												if poll().Ended && highlighted() {
													st.FontWeight = core.FontWeightSemibold
												}
												return st
											},
										},
										core.Show{
											When: resultsShown,
											Then: func(cx *core.Scope) core.Node {
												return core.Text{
													ContentFunc: func() string { return locales.MsgPollVotes(cx, item().Votes) },
													MaxLines:    1,
													StyleFunc: func() core.Style {
														return core.Style{FlexShrink: core.NoShrink, FontSize: a.chatTextPt(kit.Pt(cx, 12)), LineHeight: a.chatTextPt(kit.Pt(cx, pollAnswerLine)), Color: a.roles().TextMuted}
													},
												}
											},
										},
									},
								},
								// The bar track and fill stay mounted at 0% width while results are
								// hidden so first-vote reveals grow smoothly from zero.
								core.View{
									StyleFunc: func() core.Style {
										st := core.Style{
											Height:       core.Pt(kit.Pt(cx, 4)),
											CornerRadius: kit.Pt(cx, 2),
											Overflow:     core.Hidden,
											Transition:   kit.TransitionBg(),
										}
										if resultsShown() {
											st.Background = a.roles().FillStrong
										}
										return st
									},
									Children: []core.Node{
										core.View{
											StyleFunc: func() core.Style {
												p := a.roles()
												fill := p.TextFaint
												if highlighted() {
													fill = p.Accent
												}
												width := float32(0)
												if resultsShown() {
													width = float32(100 * share())
												}
												return core.Style{
													Width:        core.Pct(width),
													Height:       core.Pct(100),
													CornerRadius: kit.Pt(cx, 2),
													Background:   fill,
													Transition:   kit.TransitionDataBar(),
												}
											},
										},
									},
								},
							},
						},
					},
				}
			}

			footerText := func() string {
				p := poll()
				switch {
				case p.Ended:
					return locales.MsgPollFinalResults(cx, p.Voters)
				case !p.Disclosed:
					return locales.MsgPollVotesWithNote(cx, locales.MsgPollVoters(cx, p.Voters), locales.MsgPollResultsAtEnd(cx))
				case len(own()) == 0:
					return locales.MsgPollVotesWithNote(cx, locales.MsgPollVoters(cx, p.Voters), locales.MsgPollVoteToSee(cx))
				default:
					return locales.MsgPollVoters(cx, p.Voters)
				}
			}

			return core.View{
				TestID: "poll-card",
				StyleFunc: func() core.Style {
					p := a.roles()
					return core.Style{
						MaxWidth:     core.Pt(kit.Pt(cx, pollCardMaxWidth)),
						Direction:    core.Column,
						Gap:          kit.Pt(cx, 4),
						Padding:      kit.EdgesXY(kit.Pt(cx, pollCardPadX), kit.Pt(cx, pollCardPadY)),
						Margin:       core.Edges{Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 2)},
						CornerRadius: kit.Pt(cx, 10),
						Background:   p.Card,
					}
				},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), Height: core.Pt(a.chatTextPt(kit.Pt(cx, pollCaptionHeight)))}
						},
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.ChartBar(),
								Style: core.Style{FontSize: kit.Pt(cx, 14), Color: theme.ColorTextMuted},
							},
							core.Text{
								ContentFunc: func() string {
									if poll().Ended {
										return locales.MsgPollEnded(cx)
									}
									return locales.MsgPoll(cx)
								},
								MaxLines: 1,
								StyleFunc: func() core.Style {
									return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12)), Color: a.roles().TextMuted}
								},
							},
						},
					},
					core.Text{
						TestID:      "poll-question",
						ContentFunc: func() string { return poll().Question },
						Selectable:  core.SelectableOn,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 14.5)), LineHeight: a.chatTextPt(kit.Pt(cx, pollQuestionLine)), FontWeight: core.FontWeightSemibold, Color: a.roles().Text}
						},
					},
					core.Show{
						When: multiple,
						Then: func(cx *core.Scope) core.Node {
							return core.Text{
								ContentFunc: func() string { return locales.MsgPollChooseUpTo(cx, poll().MaxSelections) },
								MaxLines:    1,
								StyleFunc: func() core.Style {
									return core.Style{FontSize: a.chatTextPt(kit.Pt(cx, 12)), LineHeight: a.chatTextPt(kit.Pt(cx, pollHintHeight)), Color: a.roles().TextMuted}
								},
							}
						},
					},
					core.View{
						Role:      core.RoleGroup,
						LabelFunc: func() string { return poll().Question },
						Style:     core.Style{Direction: core.Column, Gap: kit.Pt(cx, pollAnswerGap), Margin: core.Edges{Top: kit.Pt(cx, 6), Left: kit.Pt(cx, -8), Right: kit.Pt(cx, -8)}},
						Children: []core.Node{
							core.Each(func() []state.PollAnswer { return poll().Answers }, func(ans state.PollAnswer) string { return ans.ID },
								func(cx *core.Scope, item func() state.PollAnswer, _ func() int) core.Node {
									// A poll's kind of choice never changes, but a reused
									// row may show another poll.
									return core.Show{
										When: multiple,
										Then: func(cx *core.Scope) core.Node { return answerRow(cx, item, core.RoleCheckbox) },
										Else: func(cx *core.Scope) core.Node { return answerRow(cx, item, core.RoleRadio) },
									}
								}),
						},
					},
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10), Height: core.Pt(a.chatTextPt(kit.Pt(cx, pollFooterHeight)))}
						},
						Children: []core.Node{
							core.Text{
								TestID:      "poll-footer",
								ContentFunc: footerText,
								MaxLines:    1,
								StyleFunc: func() core.Style {
									return core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FontSize: a.chatTextPt(kit.Pt(cx, 12)), Color: a.roles().TextMuted}
								},
							},
							core.Show{
								When: canEnd.Get,
								Then: func(cx *core.Scope) core.Node {
									return kit.CompactButton(cx, func() string { return locales.MsgPollEnd(cx) }, kit.ButtonFlat, func() {
										if m := msgAt(); isPollMessage(m) {
											cp := *m
											a.openEndPollConfirm(&cp)
										}
									})
								},
							},
						},
					},
				},
			}
		},
	}
}

// pollIndicator is the round (one answer) or square (several) mark in front
// of an answer, filled while the user has picked it.
func (a *App) pollIndicator(picked, multiple func() bool) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			p := a.roles()
			st := core.Style{
				Width:          core.Pt(a.uiPt(18)),
				Height:         core.Pt(a.uiPt(18)),
				Margin:         core.Edges{Top: 0.5},
				CornerRadius:   a.uiPt(999),
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				FlexShrink:     core.NoShrink,
			}
			if multiple() {
				st.CornerRadius = a.uiPt(5)
			}
			if picked() {
				st.Background = p.Accent
			} else {
				st.BorderWidth = a.uiPt(1.5)
				st.BorderColor = p.TextFaint
			}
			return st
		},
		Children: []core.Node{
			core.Show{
				When: picked,
				Then: func(*core.Scope) core.Node {
					return core.Icon{
						SVG:   lucide.Check(),
						Style: core.Style{FontSize: a.uiPt(12), Color: theme.ColorOnAccent},
					}
				},
			},
		},
	}
}

// openEndPollConfirm asks before ending a poll, since an ended poll cannot be
// opened again.
func (a *App) openEndPollConfirm(initial *state.Message) {
	if initial == nil {
		return
	}
	presentActionPopup(a, "end-poll", initial, func(ctl *actionPopupCtl[*state.Message]) actionPopupSpec {
		cx := ctl.Cx
		return actionPopupSpec{
			Title:    func() string { return locales.ModalEndPollTitle(cx) },
			Padding:  core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 16)},
			OwnError: true,
			Body: []core.Node{
				core.Text{
					ContentFunc: func() string { return locales.ModalEndPollDesc(cx) },
					Style:       core.Style{FontSize: kit.Pt(cx, 13), LineHeight: kit.Pt(cx, 19), Color: theme.ColorTextSecondary},
				},
			},
			ConfirmLabel: func() string { return locales.MsgPollEnd(cx) },
			ConfirmStyle: kit.ButtonSuggested,
			Prepare: func() (func(context.Context) error, func()) {
				m, svc, rootCx := ctl.Target(), a.matrix, a.rootCx
				ctl.Dismiss()
				if m == nil || svc == nil {
					return nil, nil
				}
				roomID, pollID := m.RoomID, m.EventID
				go func() {
					if err := svc.EndPoll(context.Background(), roomID, pollID); err != nil && rootCx != nil {
						rootCx.Post(func() {
							a.showErrorToast(err, locales.MsgPollEndFailed(rootCx, format.MatrixError(locales.For(rootCx), err)))
						})
					}
				}()
				return nil, nil
			},
		}
	})
}
