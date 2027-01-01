// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/rs/zerolog/log"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func (a *App) applyCallDevices(cx *core.Scope, fn func(p *config.CallPrefs)) {
	a.setCallPrefs(fn)
	root := a.callScope(cx)
	prefs := a.audioPrefs()
	instance := a.activeCall.GetUntracked().InstanceID
	go func() {
		if err := a.calls.SetDevices(root, instance, prefs); err != nil {
			log.Warn().Err(err).Msg("Failed to switch call audio devices")
		}
	}()
}

func (a *App) applyCallCamera(cx *core.Scope, fn func(p *config.CallPrefs)) {
	a.setCallPrefs(fn)
	if a.calls == nil {
		return
	}
	msg := locales.CallCameraFailed(cx)
	a.calls.SetCamera(a.activeCall.GetUntracked().InstanceID, a.cameraVideoOptions(), a.callFailureToast(msg))
}

func (a *App) callFailureToast(msg string) func() {
	instance := a.activeCall.GetUntracked().InstanceID
	return func() {
		if a.currentCall(instance) {
			a.showToast(msg)
		}
	}
}

// callHasNotices reports whether there is any active audio or security notice
// worth surfacing for the running call.
func (a *App) callHasNotices() bool {
	st := a.activeCall.Get()
	if !st.Active() {
		return false
	}
	return st.UnknownStreams > 0 || st.SendHealth != state.CallSendOK || st.DirectCall != state.DirectCallNone || (st.Phase == state.CallConnected && !st.EchoCancellation) || st.PushToTalk
}

func (a *App) callNoticeSummary(cx *core.Scope) string {
	st := a.activeCall.Get()
	var parts []string
	if st.UnknownStreams > 0 {
		parts = append(parts, locales.CallUnknownStreams(cx))
	}
	if text := callSendHealthText(cx, st.SendHealth); text != "" {
		parts = append(parts, text)
	}
	switch st.DirectCall {
	case state.DirectCallDirect:
		parts = append(parts, locales.CallDirectNotice(cx))
	case state.DirectCallRelayed:
		parts = append(parts, locales.CallRelayedNotice(cx))
	}
	if st.Phase == state.CallConnected && !st.EchoCancellation {
		parts = append(parts, locales.CallNoEchoCancel(cx))
	}
	if st.PushToTalk {
		parts = append(parts, locales.CallPushToTalkHint(cx, keyLabel(a.pushToTalkKey())))
	}
	if len(parts) == 0 {
		return locales.CallNotices(cx)
	}
	return strings.Join(parts, "\n")
}

// callNoticesButton renders a quiet .flat icon button that opens a popover with
// active notices (unknown streams, missing echo cancellation, PTT hint), keeping
// both the sidebar dock and stage header free of vertical layout shift.
func (a *App) callNoticesButton(cx *core.Scope, testID string) core.Node {
	open := core.NewSignal(cx, false)
	noticeRow := func(icon func() *core.SVG, text func() string, warn bool) core.Node {
		return core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
			Children: []core.Node{
				core.Icon{
					SVG: icon(),
					StyleFunc: func() core.Style {
						p := a.roles()
						c := p.TextSecondary
						if warn {
							c = p.Warning
						}
						return core.Style{FontSize: kit.Pt(cx, 14), Color: c, FlexShrink: core.NoShrink}
					},
				},
				core.Text{
					ContentFunc: text,
					Style:       core.Style{FontSize: kit.Pt(cx, 12.5), Color: theme.ColorText, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
				},
			},
		}
	}

	label := func() string { return locales.CallNotices(cx) }
	trigger := core.View{
		TestID:    testID,
		LabelFunc: label,
		Tooltip:   a.tooltipFunc(func() string { return a.callNoticeSummary(cx) }),
		StyleFunc: func() core.Style {
			p := a.roles()
			bg := core.Transparent
			if open.Get() {
				bg = p.Active
			}
			return core.Style{
				Width:          core.Pt(kit.Pt(cx, 28)),
				Height:         core.Pt(kit.Pt(cx, 28)),
				CornerRadius:   kit.Pt(cx, 7),
				Background:     bg,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         core.CursorPointer,
				FlexShrink:     core.NoShrink,
				Hover:          &core.Style{Background: p.Hover},
			}
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					st := a.activeCall.Get()
					switch {
					case st.UnknownStreams > 0:
						return lucide.ShieldAlert()
					case st.SendHealth != state.CallSendOK:
						return lucide.MicOff()
					case st.DirectCall == state.DirectCallDirect:
						return lucide.Globe()
					case st.DirectCall == state.DirectCallRelayed:
						return lucide.Shield()
					case st.Phase == state.CallConnected && !st.EchoCancellation:
						return lucide.Headphones()
					default:
						return lucide.Mic()
					}
				},
				StyleFunc: func() core.Style {
					p := a.roles()
					c := p.TextSecondary
					st := a.activeCall.Get()
					if st.UnknownStreams > 0 || st.SendHealth != state.CallSendOK || st.DirectCall == state.DirectCallDirect {
						c = p.Warning
					}
					return core.Style{FontSize: kit.Pt(cx, 14), Color: c}
				},
			},
		},
	}

	return core.Show{
		When: a.callHasNotices,
		Then: func(cx *core.Scope) core.Node {
			return base.Popover{
				Open:          open.Get,
				OnOpenChange:  func(v bool, _ base.Reason) { open.Set(v) },
				Placement:     core.PlaceTop,
				Align:         core.AlignEnd,
				Offset:        kit.Pt(cx, 6),
				Margin:        kit.Pt(cx, 8),
				LabelFunc:     label,
				StartingStyle: popoverEnterStyle(cx, motionFromBelow),
				EndingStyle:   popoverExitStyle(),
				PopupStyleFunc: func() core.Style {
					p := a.roles()
					return core.Style{
						Width:        core.Pt(kit.Pt(cx, 272)),
						MaxWidth:     core.Pct(90),
						Padding:      core.All(kit.Pt(cx, 12)),
						Gap:          kit.Pt(cx, 10),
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
					core.Show{
						When: func() bool { return a.activeCall.Get().UnknownStreams > 0 },
						Then: func(cx *core.Scope) core.Node {
							return noticeRow(lucide.ShieldAlert, func() string { return locales.CallUnknownStreams(cx) }, true)
						},
					},
					core.Show{
						When: func() bool { return a.activeCall.Get().SendHealth != state.CallSendOK },
						Then: func(cx *core.Scope) core.Node {
							return noticeRow(lucide.MicOff, func() string { return callSendHealthText(cx, a.activeCall.Get().SendHealth) }, true)
						},
					},
					core.Show{
						When: func() bool { return a.activeCall.Get().DirectCall == state.DirectCallDirect },
						Then: func(cx *core.Scope) core.Node {
							return noticeRow(lucide.Globe, func() string { return locales.CallDirectNotice(cx) }, true)
						},
					},
					core.Show{
						When: func() bool { return a.activeCall.Get().DirectCall == state.DirectCallRelayed },
						Then: func(cx *core.Scope) core.Node {
							return noticeRow(lucide.Shield, func() string { return locales.CallRelayedNotice(cx) }, false)
						},
					},
					core.Show{
						When: func() bool {
							st := a.activeCall.Get()
							return st.Phase == state.CallConnected && !st.EchoCancellation
						},
						Then: func(cx *core.Scope) core.Node {
							return noticeRow(lucide.Headphones, func() string { return locales.CallNoEchoCancel(cx) }, false)
						},
					},
					core.Show{
						When: func() bool { return a.activeCall.Get().PushToTalk },
						Then: func(cx *core.Scope) core.Node {
							return noticeRow(lucide.Mic, func() string { return locales.CallPushToTalkHint(cx, keyLabel(a.pushToTalkKey())) }, false)
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Padding: core.Edges{Top: kit.Pt(cx, 2)}},
						Children: []core.Node{
							a.adwCompactButton(cx, func() string { return locales.CallSettings(cx) }, adwButtonRegular, a.callAction(cx, func() {
								open.Set(false)
								a.openCallSettings()
							})),
						},
					},
				},
			}
		},
	}
}

// callMicButton renders the standard .flat monochrome microphone toggle.
// Right-clicking opens a quick microphone selector refreshed on open.
func (a *App) callMicButton(cx *core.Scope) core.Node {
	return a.callMicMenu(cx, a.callMicToggle(cx), nil)
}

func (a *App) callMicToggle(cx *core.Scope) core.View {
	instance := a.activeCall.GetUntracked().InstanceID
	muted := func() bool { return a.activeCall.Get().Muted }
	ptt := func() bool { return a.activeCall.Get().PushToTalk }

	mic := a.adwIconButtonFunc(cx,
		func() *core.SVG {
			if muted() {
				return lucide.MicOff()
			}
			return lucide.Mic()
		},
		func() string {
			if ptt() {
				return locales.CallPushToTalkHint(cx, keyLabel(a.pushToTalkKey()))
			}
			if muted() {
				return locales.CallUnmute(cx)
			}
			return locales.CallMute(cx)
		},
		muted,
		a.callAction(cx, func() {
			if !ptt() {
				m := !muted()
				go a.presentation.media.SetMuted(instance, m)
			}
		}),
	)
	mic.TestID = "call-mic-toggle"
	mic.Disabled = ptt

	return mic
}

// Leaving a call is destructive; ordinary close buttons stay neutral on hover.
func (a *App) callLeaveIconButton(cx *core.Scope, testID string) core.View {
	instance := a.activeCall.GetUntracked().InstanceID
	label := func() string { return locales.CallLeave(cx) }
	press := a.callAction(cx, func() { go a.presentation.media.LeaveInstance(instance) })
	hovered := core.NewSignal(cx, false)
	pressed := core.NewSignal(cx, false)
	return core.View{
		TestID:    testID,
		LabelFunc: label,
		Tooltip:   a.tooltipFunc(label),
		OnMouseEnter: func(core.MouseEvent) {
			hovered.Set(true)
		},
		OnMouseLeave: func(core.MouseEvent) {
			hovered.Set(false)
			pressed.Set(false)
		},
		OnMouseDown: func(e core.MouseButtonEvent) {
			if a.backMouseButton(cx, e) {
				return
			}
			pressed.Set(true)
		},
		OnMouseUp: func(core.MouseButtonEvent) {
			pressed.Set(false)
		},
		OnPress: func(core.PressEvent) {
			hovered.Set(false)
			pressed.Set(false)
			press()
		},
		StyleFunc: func() core.Style {
			p := a.roles()
			bg := p.Fill
			if pressed.Get() {
				bg = p.Active.Over(p.Danger)
			} else if hovered.Get() {
				bg = p.Danger
			}
			return core.Style{
				Width:          core.Pt(kit.Pt(cx, 32)),
				Height:         core.Pt(kit.Pt(cx, 32)),
				CornerRadius:   kit.Pt(cx, 8),
				Background:     bg,
				FlexShrink:     core.NoShrink,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         core.CursorPointer,
				Transition:     kit.TransitionBg(),
			}
		},
		Children: []core.Node{
			core.Icon{
				SVG: lucide.PhoneOff(),
				StyleFunc: func() core.Style {
					p := a.roles()
					fg := p.Text
					if hovered.Get() || pressed.Get() {
						fg = p.OnAccent
					}
					return core.Style{FontSize: kit.Pt(cx, 15), Color: fg}
				},
			},
		},
	}
}

func (a *App) callStopSharingButton(cx *core.Scope) core.Node {
	btn := a.adwIconButtonFunc(cx, lucide.ScreenShareOff,
		func() string { return locales.CallScreenShareStop(cx) }, nil,
		a.callAction(cx, a.stopSharing))
	btn.TestID = "call-compact-stop-sharing"
	return btn
}

func (a *App) callCameraButton(cx *core.Scope) core.Node {
	return core.Show{
		When: func() bool { return a.activeCall.Get().Capabilities.Video },
		Then: func(cx *core.Scope) core.Node {
			camOn := func() bool { return a.activeCall.Get().CameraOn }
			btn := a.adwIconButtonFunc(cx,
				func() *core.SVG {
					if a.activeCall.Get().CameraPending {
						return lucide.X()
					}
					if camOn() {
						return lucide.Video()
					}
					return lucide.VideoOff()
				},
				func() string {
					if a.activeCall.Get().CameraPending {
						return locales.CommonCancel(cx)
					}
					if camOn() {
						return locales.CallCameraOff(cx)
					}
					return locales.CallCameraOn(cx)
				},
				camOn, a.callAction(cx, func() {
					msg := locales.CallCameraFailed(cx)
					a.calls.ToggleVideo(a.activeCall.GetUntracked().InstanceID, state.CallStreamCamera, a.cameraVideoOptions(), a.callFailureToast(msg))
				}),
			)
			btn.TestID = "call-camera-toggle"
			return btn
		},
	}
}

// A running share must remain stoppable even if capture becomes unavailable.
func (a *App) callCapabilityControls(cx *core.Scope) core.Node {
	return core.Group{
		a.callCameraButton(cx),
		core.Show{
			When: func() bool {
				st := a.activeCall.Get()
				return st.Capabilities.ScreenShare || st.ScreenPending || st.ScreenSharing
			},
			Then: func(cx *core.Scope) core.Node {
				sharing := func() bool { return a.activeCall.Get().ScreenSharing }
				btn := a.adwIconButtonFunc(cx,
					func() *core.SVG {
						if a.activeCall.Get().ScreenPending {
							return lucide.X()
						}
						if sharing() {
							return lucide.ScreenShareOff()
						}
						return lucide.ScreenShare()
					},
					func() string {
						if a.activeCall.Get().ScreenPending {
							return locales.CommonCancel(cx)
						}
						if sharing() {
							return locales.CallScreenShareStop(cx)
						}
						return locales.CallScreenShareStart(cx)
					},
					sharing, a.callAction(cx, func() {
						if sharing() || a.activeCall.Get().ScreenPending {
							a.stopSharing()
							return
						}
						msg := locales.CallScreenFailed(cx)
						opts := a.screenVideoOptions()
						opts.Audio = opts.Audio && a.activeCall.Get().Capabilities.ScreenAudio
						a.calls.ToggleVideo(a.activeCall.GetUntracked().InstanceID, state.CallStreamScreen, opts, a.callFailureToast(msg))
					}),
				)
				btn.TestID = "call-screenshare-toggle"
				return btn
			},
		},
		core.Show{
			When: func() bool {
				st := a.activeCall.Get()
				return st.Capabilities.ScreenShare && st.Capabilities.ScreenAudio
			},
			Then: func(cx *core.Scope) core.Node {
				locked := func() bool {
					st := a.activeCall.Get()
					return st.ScreenSharing || st.ScreenPending
				}
				audioOn := func() bool {
					if locked() {
						return a.activeCall.Get().ScreenAudio == state.CallScreenAudioActive
					}
					return a.callPrefs.Get().ScreenAudio
				}
				btn := a.adwIconButtonFunc(cx,
					func() *core.SVG {
						if audioOn() {
							return lucide.Volume2()
						}
						return lucide.VolumeX()
					},
					func() string {
						if locked() {
							if audioOn() {
								return locales.CallScreenAudioActive(cx)
							}
							return locales.CallScreenAudioInactive(cx)
						}
						if audioOn() {
							return locales.CallScreenAudioOff(cx)
						}
						return locales.CallScreenAudioOn(cx)
					},
					audioOn,
					a.callAction(cx, func() {
						if locked() {
							return
						}
						a.setCallPrefs(func(p *config.CallPrefs) { p.ScreenAudio = !p.ScreenAudio })
					}),
				)
				btn.Disabled = locked
				btn.TestID = "call-screenaudio-toggle"
				return btn
			},
		},
	}
}

func (a *App) callStageControlBar(cx *core.Scope, floating func() bool, onMenuChange func(bool)) core.View {
	return core.View{
		TestID: "call-stage-controls",
		StyleFunc: func() core.Style {
			var st core.Style
			gap := kit.Pt(cx, 4)
			if floating() {
				st = a.floatingToolbarStyle(cx, a.mediaOverlaySurfaceStyle(kit.Pt(cx, 12)))
				st.Padding = core.All(kit.Pt(cx, 2) + gap)
			}
			st.Direction = core.Row
			st.AlignItems = core.AlignCenter
			st.JustifyContent = core.JustifyCenter
			st.Gap = gap
			st.Wrap = core.Wrap
			st.MaxWidth = core.Pct(100)
			return st
		},
		Children: []core.Node{
			a.callMicMenu(cx, a.callMicToggle(cx), onMenuChange),
			a.callCapabilityControls(cx),
			a.callDevicesDropdown(cx, true, onMenuChange),
			core.View{Style: core.Style{Width: core.Pt(kit.Pt(cx, 8))}},
			a.callLeaveIconButton(cx, "call-stage-leave"),
		},
	}
}

// callDockControls renders the compact .flat control row inside the sidebar Call Dock.
func (a *App) callDockControls(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 4)},
		Children: []core.Node{
			a.callMicButton(cx),
			a.callCapabilityControls(cx),
			a.callDevicesDropdown(cx, false, nil),
			core.View{Style: core.Style{FlexGrow: 1}},
			a.callLeaveIconButton(cx, "call-dock-leave"),
		},
	}
}

// callSendHealthText says why this device's audio does not reach the call, or
// "" when it does.
func callSendHealthText(cx *core.Scope, h state.CallSendHealth) string {
	switch h {
	case state.CallSendNotPublished:
		return locales.CallSendNotPublished(cx)
	case state.CallSendUnconfirmed:
		return locales.CallSendUnconfirmed(cx)
	}
	return ""
}
