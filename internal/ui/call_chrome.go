// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/rs/zerolog/log"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func speakingRing(cx *core.Scope, speaking func() bool) *core.AnimatedValue {
	level := core.NewAnimatedValue(cx, 0)
	active := core.NewMemo(cx, speaking)
	env := cx.Env()
	cx.Effect(func() {
		if env.ReduceMotion() {
			if active.Get() {
				level.Set(1)
			} else {
				level.Set(0)
			}
			return
		}
		fade := core.TimingConfig{Duration: 240 * time.Millisecond, Easing: core.Easing{Kind: core.EasingCubic, Mode: core.EaseModeInOut}}
		if !active.Get() {
			cx.StartAnimation(core.Timing(level, 0, fade), nil)
			return
		}
		breath := fade
		breath.Duration = 1100 * time.Millisecond
		pulse := core.Sequence(
			core.Timing(level, 1, fade),
			core.LoopOn(core.Sequence(core.Timing(level, 0.55, breath), core.Timing(level, 1, breath)), 0),
		)
		cx.StartAnimation(core.AtFrameRate(pulse, kit.MotionLoopFPS), nil)
	})
	return level
}

// callAvatarRow shows up to callBannerAvatars members ringed in accent while
// speaking, followed by a neutral "+N" counter pill when more members are in call.
func (a *App) callAvatarRow(cx *core.Scope, roomID func() id.RoomID) core.Node {
	members := func() []state.CallParticipant {
		ps := a.roomCall(roomID()).Participants
		if len(ps) > callBannerAvatars {
			ps = ps[:callBannerAvatars]
		}
		return ps
	}
	extra := func() int {
		n := len(a.roomCall(roomID()).Participants) - callBannerAvatars
		if n < 0 {
			return 0
		}
		return n
	}
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 4), FlexShrink: core.NoShrink},
		Children: []core.Node{
			core.Each(members, func(p state.CallParticipant) string { return p.MemberID }, func(cx *core.Scope, item func() state.CallParticipant, _ func() int) core.Node {
				level := speakingRing(cx, func() bool { return a.activeCall.Get().Speaking[item().MemberID] })
				return core.View{
					LabelFunc: func() string { return item().Name },
					Tooltip:   kit.Tooltip(func() string { return item().Name }),
					StyleFunc: func() core.Style {
						ring := core.Interpolate(level, core.Interpolation{
							Input:  []float64{0, 1},
							Colors: []core.Color{core.Transparent, a.roles().Accent},
						})
						return core.Style{CornerRadius: kit.Pt(cx, 999), BorderWidth: kit.Pt(cx, 2), Padding: core.All(1), Animated: &core.AnimatedStyle{BorderColor: ring}}
					},
					Children: []core.Node{
						a.adwAvatar(cx,
							func() id.ContentURIString { return item().AvatarMXC },
							func() string { return state.AbbrFor(item().Name) },
							func() int { return item().ColorIdx },
							kit.Pt(cx, callAvatarSize), kit.Pt(cx, 999), kit.Pt(cx, 11)),
					},
				}
			}),
			core.Show{
				When: func() bool { return extra() > 0 },
				Then: func(*core.Scope) core.Node {
					return core.View{
						TestID: "call-banner-overflow",
						Style: core.Style{
							Height:         core.Pt(kit.Pt(cx, callAvatarSize)),
							MinWidth:       core.Pt(kit.Pt(cx, callAvatarSize)),
							Padding:        kit.EdgesXY(kit.Pt(cx, 6), 0),
							CornerRadius:   kit.Pt(cx, 999),
							Background:     theme.ColorFill,
							AlignItems:     core.AlignCenter,
							JustifyContent: core.JustifyCenter,
						},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return fmt.Sprintf("+%d", extra()) },
								Style:       core.Style{FontSize: kit.Pt(cx, 11), FontWeight: core.FontWeightSemibold, Color: theme.ColorTextSecondary},
							},
						},
					}
				},
			},
		},
	}
}

func (a *App) callParticipantsPopover(cx *core.Scope, roomID func() id.RoomID, trigger core.Node) core.Node {
	open := core.NewSignal(cx, false)
	members := func() []state.CallParticipant { return a.roomCall(roomID()).Participants }
	return base.Popover{
		Style:         core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
		Open:          open.Get,
		OnOpenChange:  func(v bool, _ base.Reason) { open.Set(v) },
		Placement:     core.PlaceBottom,
		Align:         core.AlignStart,
		Offset:        kit.Pt(cx, 6),
		Margin:        kit.Pt(cx, 8),
		LabelFunc:     func() string { return locales.CallParticipantsTitle(cx) },
		TestID:        "call-banner-participants",
		StartingStyle: kit.PopoverEnterStyle(cx, kit.MotionFromAbove),
		EndingStyle:   kit.PopoverExitStyle(),
		PopupStyleFunc: func() core.Style {
			p := a.roles()
			return core.Style{
				Width:        core.Pt(kit.Pt(cx, 268)),
				MaxWidth:     core.Pct(90),
				Padding:      core.All(kit.Pt(cx, 10)),
				Gap:          kit.Pt(cx, 8),
				CornerRadius: kit.Pt(cx, 12),
				Background:   p.Popover,
				BorderWidth:  1,
				BorderColor:  p.Border,
				Color:        p.Text,
				FontFamily:   kit.OverlayFontFamily(cx),
				Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: p.Shadow}},
				Transition:   kit.TransitionPopover(),
			}
		},
		Trigger: trigger,
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string { return locales.CallMembers(cx, len(members())) },
				Style: core.Style{
					FontSize:   kit.Pt(cx, 12),
					FontWeight: core.FontWeightSemibold,
					Color:      theme.ColorTextMuted,
					Padding:    kit.EdgesXY(kit.Pt(cx, 4), kit.Pt(cx, 2)),
				},
			},
			core.Scroll{
				Style: core.Style{MaxHeight: core.Pt(kit.Pt(cx, 240))},
				Children: []core.Node{
					core.View{
						Style: core.Style{Gap: kit.Pt(cx, 4)},
						Children: []core.Node{
							core.Each(members, func(p state.CallParticipant) string { return p.MemberID },
								func(cx *core.Scope, item func() state.CallParticipant, _ func() int) core.Node {
									level := speakingRing(cx, func() bool { return a.activeCall.Get().Speaking[item().MemberID] })
									user := func() id.UserID { return item().UserID }
									return a.callPeerAudioMenu(cx, user, core.Untracked(cx, item).Own, nil, core.View{
										Style: core.Style{
											Direction:  core.Row,
											AlignItems: core.AlignCenter,
											Gap:        kit.Pt(cx, 8),
											Padding:    kit.EdgesXY(kit.Pt(cx, 4), kit.Pt(cx, 3)),
										},
										Children: []core.Node{
											core.View{
												StyleFunc: func() core.Style {
													ring := core.Interpolate(level, core.Interpolation{
														Input:  []float64{0, 1},
														Colors: []core.Color{core.Transparent, a.roles().Accent},
													})
													return core.Style{CornerRadius: kit.Pt(cx, 999), BorderWidth: kit.Pt(cx, 2), Padding: core.All(1), Animated: &core.AnimatedStyle{BorderColor: ring}}
												},
												Children: []core.Node{
													a.adwAvatar(cx,
														func() id.ContentURIString { return item().AvatarMXC },
														func() string { return state.AbbrFor(item().Name) },
														func() int { return item().ColorIdx },
														kit.Pt(cx, 24), kit.Pt(cx, 999), kit.Pt(cx, 10)),
												},
											},
											core.Text{
												ContentFunc: func() string {
													p := item()
													if p.Own {
														return p.Name + " (" + locales.CallYou(cx) + ")"
													}
													return p.Name
												},
												MaxLines: 1,
												Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), Color: theme.ColorText},
											},
											core.Show{
												When: func() bool { return item().ScreenSharing },
												Then: func(*core.Scope) core.Node {
													return core.Icon{SVG: lucide.Monitor(), Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary}}
												},
											},
											core.Show{
												When: func() bool { return item().VideoOn },
												Then: func(*core.Scope) core.Node {
													return core.Icon{SVG: lucide.Video(), Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary}}
												},
											},
											core.Show{
												When: func() bool { return item().AudioMuted },
												Then: func(*core.Scope) core.Node {
													return core.Icon{SVG: lucide.MicOff(), Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary}}
												},
											},
											a.callPeerMutedIcon(cx, user, kit.Pt(cx, 13)),
											a.callReceiveHealthIcon(cx, func() string { return item().MemberID }, kit.Pt(cx, 13)),
										},
									})
								}),
						},
					},
				},
			},
		},
	}
}

// roomCallBanner sits under the room header while the room has members in a call
// and the room's call stage is not currently open.
func (a *App) roomCallBanner(cx *core.Scope) core.Node {
	roomID := a.selectedRoom.Get
	return core.Show{
		When: func() bool {
			rid := roomID()
			if !a.roomCall(rid).Ongoing() {
				return false
			}
			if a.callStageVisible(rid) || a.inCallHere(rid) && a.presentation.externalStage() {
				return false
			}
			if a.isSinglePane() && a.inCallHere(rid) {
				return false
			}
			return true
		},
		Then: func(cx *core.Scope) core.Node {
			participantsTrigger := core.View{
				TestID:    "call-banner-summary",
				LabelFunc: func() string { return locales.CallParticipantsTitle(cx) },
				Style: core.Style{
					FlexGrow:     1,
					MinWidth:     core.Pt(0),
					Direction:    core.Row,
					AlignItems:   core.AlignCenter,
					Gap:          kit.Pt(cx, 10),
					Padding:      kit.EdgesXY(kit.Pt(cx, 6), kit.Pt(cx, 4)),
					CornerRadius: kit.Pt(cx, 8),
					Cursor:       core.CursorPointer,
					Hover:        &core.Style{Background: theme.ColorHover},
				},
				Children: []core.Node{
					core.Icon{SVG: lucide.PhoneCall(), Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink}},
					a.callAvatarRow(cx, roomID),
					core.Text{
						ContentFunc: func() string {
							rc := a.roomCall(roomID())
							if rc.Ringing {
								return locales.CallRinging(cx)
							}
							return locales.CallMembers(cx, len(rc.Participants))
						},
						MaxLines: 1,
						Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary},
					},
				},
			}
			return core.View{
				TestID: "room-call-banner",
				Style: core.Style{
					FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10),
					Padding: kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 6)), Borders: core.Edges{Bottom: 1}, BorderColor: theme.ColorHairline,
				},
				Children: []core.Node{
					a.callParticipantsPopover(cx, roomID, participantsTrigger),
					core.Show{
						When: func() bool { return a.inCallHere(roomID()) },
						Then: a.callContent(func(cx *core.Scope) core.Node {
							instance := a.activeCall.GetUntracked().InstanceID
							return kit.CompactButton(cx, func() string { return locales.CallShowStage(cx) }, kit.ButtonRegular, a.callAction(cx, func() { a.returnToCall(instance) }))
						}),
						Else: func(cx *core.Scope) core.Node {
							return kit.CompactButton(cx, func() string { return locales.CallJoin(cx) }, kit.ButtonRegular, func() { a.startCall(cx, roomID()) })
						},
					},
				},
			}
		},
	}
}

// callStartedRow lets a "started a call" line join the call while it runs.
func (a *App) callStartedRow(cx *core.Scope, row core.View, roomID func() id.RoomID) core.View {
	ongoing := func() bool { return a.roomCall(roomID()).Ongoing() && !a.inCallHere(roomID()) }
	base := row.Style
	row.Style = core.Style{}
	row.Role = core.RoleButton
	row.LabelFunc = func() string { return locales.CallJoin(cx) }
	row.OnPress = func(core.PressEvent) {
		if ongoing() {
			a.startCall(cx, roomID())
		}
	}
	row.StyleFunc = func() core.Style {
		st := base
		if ongoing() {
			st.Cursor = core.CursorPointer
			st.CornerRadius = kit.Pt(cx, 8)
			st.Hover = &core.Style{Background: a.roles().Hover}
		}
		return st
	}
	return row
}

// roomCallIndicator marks a room-list row whose room has a call, with its member count.
// The room this device is currently connected to is accented to stand out at a glance.
func (a *App) roomCallIndicator(cx *core.Scope, roomID func() id.RoomID) core.Node {
	count := func() int { return len(a.roomCall(roomID()).Participants) }
	return core.Show{
		When: func() bool { return count() > 0 },
		Then: func(cx *core.Scope) core.Node {
			label := func() string { return locales.CallMembers(cx, count()) }
			color := func() core.Color {
				p := a.roles()
				if a.inCallHere(roomID()) {
					return p.Accent
				}
				return p.TextSecondary
			}
			return core.View{
				LabelFunc: label,
				Tooltip:   kit.Tooltip(label),
				Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 3), FlexShrink: core.NoShrink},
				Children: []core.Node{
					core.Icon{SVG: lucide.PhoneCall(), StyleFunc: func() core.Style { return core.Style{FontSize: kit.Pt(cx, 12), Color: color()} }},
					core.Text{ContentFunc: func() string { return fmt.Sprint(count()) }, StyleFunc: func() core.Style {
						return core.Style{FontSize: kit.Pt(cx, 11), FontWeight: core.FontWeightSemibold, Color: color()}
					}},
				},
			}
		},
	}
}

// incomingCalls lists the active account's incoming calls.
func (a *App) incomingCalls() []state.IncomingCall {
	var out []state.IncomingCall
	withCallsStore(a, func(st *state.Store) {
		active := a.activeCall.Get()
		for _, c := range st.IncomingCalls {
			if active.Active() && active.RoomID == c.RoomID {
				continue
			}
			out = append(out, c)
		}
	})
	slices.SortFunc(out, func(x, y state.IncomingCall) int { return x.Until.Compare(y.Until) })
	return out
}

// incomingCallOverlay shows incoming calls as cards at the top of the window.
func (a *App) incomingCallOverlay(cx *core.Scope) core.Node {
	return core.Show{
		When: func() bool { return len(a.incomingCalls()) > 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.Overlay{
				Topmost:       true,
				PointerEvents: core.PointerEventsBoxNone,
				StyleFunc: func() core.Style {
					// An overlay's place is in the whole window, under the
					// status bar too.
					safe := core.Insets(cx)
					return core.Style{
						Top: core.Pt(safe.Top + kit.Pt(cx, 16)), Right: core.Pt(safe.Right + kit.Pt(cx, 16)),
						Width: core.Pt(kit.Pt(cx, 336)), MaxWidth: core.Pct(92), Gap: kit.Pt(cx, 8),
					}
				},
				Children: []core.Node{
					core.Each(a.incomingCalls, func(c state.IncomingCall) id.EventID { return c.InviteID }, a.incomingCallCard),
				},
			}
		},
	}
}

func (a *App) incomingCallCard(cx *core.Scope, item func() state.IncomingCall, _ func() int) core.Node {
	subtitle := func() string {
		c := item()
		if c.HasVideo {
			if c.IsDM {
				return locales.CallVideoIncoming(cx)
			}
			return locales.CallVideoIncomingFrom(cx, c.Name)
		}
		if c.IsDM {
			return locales.CallIncoming(cx)
		}
		return locales.CallIncomingFrom(cx, c.Name)
	}
	title := func() string {
		c := item()
		if c.IsDM {
			return c.Name
		}
		return c.RoomName
	}
	decline := func() {
		c := item()
		if svc := a.matrix; svc != nil {
			go func() {
				if err := svc.Calls().DeclineCall(context.Background(), c.RoomID, c.InviteID); err != nil {
					log.Warn().Err(err).Msg("Failed to decline call")
				}
			}()
		}
	}
	inAnotherCall := func() bool { return a.activeCall.Get().Active() }
	canMuteRing := func() bool {
		c := item()
		return c.Ring && !a.callPrefs.Get().SilentRingtone && !inAnotherCall() && !a.isIncomingInviteMuted(c.InviteID)
	}

	return core.View{
		TestID:    "incoming-call",
		LabelFunc: func() string { return title() + ", " + subtitle() },
		OnPress:   func(core.PressEvent) { a.selectRoom(item().RoomID) },
		Style: core.Style{
			Background: theme.ColorPopover, BorderWidth: 1, BorderColor: theme.ColorBorder, CornerRadius: kit.Pt(cx, 12),
			Padding: core.All(kit.Pt(cx, 12)), Gap: kit.Pt(cx, 12), Cursor: core.CursorPointer,
			Shadows: []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: theme.ColorShadow}},
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 12)},
				Children: []core.Node{
					a.adwAvatar(cx,
						func() id.ContentURIString { return item().AvatarMXC },
						func() string { return state.AbbrFor(item().Name) },
						func() int { return state.ColorIndexFor(string(item().Sender)) },
						kit.Pt(cx, 40), kit.Pt(cx, 999), kit.Pt(cx, 15)),
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
						Children: []core.Node{
							core.Text{ContentFunc: title, MaxLines: 1, Style: core.Style{FontSize: kit.Pt(cx, 14), FontWeight: core.FontWeightSemibold, Color: theme.ColorText}},
							core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 5)},
								Children: []core.Node{
									core.Icon{
										SVGFunc: func() *core.SVG {
											if item().HasVideo {
												return lucide.Video()
											}
											return lucide.PhoneIncoming()
										},
										Style: core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted, FlexShrink: core.NoShrink},
									},
									core.Text{ContentFunc: subtitle, MaxLines: 1, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 12.5), Color: theme.ColorTextMuted}},
								},
							},
						},
					},
					core.Show{
						When: canMuteRing,
						Then: func(cx *core.Scope) core.Node {
							btn := kit.IconButton(cx,
								lucide.BellOff,
								func() string { return locales.CallMuteRingtone(cx) },
								nil,
								func() { a.muteIncomingInvite(item().InviteID) },
							)
							btn.TestID = "incoming-call-mute"
							return btn
						},
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, Gap: kit.Pt(cx, 8), JustifyContent: core.JustifyEnd},
				Children: []core.Node{
					kit.CompactButton(cx, func() string { return locales.CallDecline(cx) }, kit.ButtonDestructive, decline),
					kit.CompactButton(cx, func() string {
						if inAnotherCall() {
							return locales.CallSwitchAndAnswer(cx)
						}
						return locales.CallAnswer(cx)
					}, kit.ButtonSuggested, func() {
						c := item()
						a.selectRoom(c.RoomID)
						if inAnotherCall() {
							a.switchCallNow(cx, c.RoomID)
							return
						}
						a.startCall(cx, c.RoomID)
					}),
				},
			},
		},
	}
}

func (a *App) callSwitchOpen() bool {
	return a.callSwitch.Get() != ""
}

// callSwitchDialog asks before leaving one call for another.
func (a *App) callSwitchDialog(cx *core.Scope, onClosed func()) core.Node {
	closeDialog := func() {
		a.callSwitchService = nil
		a.callSwitch.Set("")
	}
	return a.adwPopup(cx, kit.PopupSpec{
		Open:     a.callSwitchOpen,
		OnClosed: onClosed,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		TitleFunc: func() string { return locales.CallSwitchTitle(cx) },
		Width:     kit.Pt(cx, 380),
		Body: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(kit.Pt(cx, 16))},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { return locales.CallSwitchBody(cx, a.activeCall.Get().RoomName) },
						Style:       core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorText},
					},
				},
			},
		},
		Footer: []core.Node{
			kit.CompactButton(cx, func() string { return locales.CommonCancel(cx) }, kit.ButtonRegular, closeDialog),
			kit.CompactButton(cx, func() string { return locales.CallSwitchConfirm(cx) }, kit.ButtonSuggested, a.callAction(cx, func() {
				svc, target, route := a.callSwitchService, a.callSwitch.Get(), a.callSwitchRoute
				closeDialog()
				a.switchCallWithRouteNow(cx, svc, target, route)
			})),
		},
	})
}
