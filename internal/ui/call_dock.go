// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"
	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// callBar is the Call Dock in leftShell. On desktop/medium windows it stays
// hidden while the room's call stage is open so there is only one control bar
// on screen at a time; it appears when viewing another room, when the stage is
// collapsed, or when a call fails. Showing or hiding it animates the layout
// within layoutScope.
func (a *App) callBar(cx *core.Scope, layoutScope *core.Ref) core.Node {
	failed := func() bool { return a.activeCall.Get().Phase == state.CallFailed }
	visible := func() bool {
		st := a.activeCall.Get()
		if !st.Active() && st.Phase != state.CallFailed {
			return false
		}
		if a.isSinglePane() {
			return a.activePane.Get() != paneChat
		}
		if st.Active() && a.stagePane() != nil {
			return false
		}
		return true
	}
	animateLayoutOnToggle(cx, layoutScope, visible, a.dockLayoutGuard, motionSurfaceLayoutAnim)
	return core.Show{
		When: visible,
		Then: a.callContent(func(cx *core.Scope) core.Node {
			return core.Show{
				When: func() bool {
					return a.usesInAppPiP() || a.presentation.externalStage()
				},
				Then: func(cx *core.Scope) core.Node { return a.compactCallStrip(cx, failed) },
				Else: func(cx *core.Scope) core.Node { return a.sidebarCallDock(cx, failed) },
			}
		}),
	}
}

// compactChatCallBar renders the compact call strip inside chatPane when
// browsing another room or when the active room's call stage is collapsed.
// Showing or hiding it animates the layout within layoutScope.
func (a *App) compactChatCallBar(cx *core.Scope, layoutScope *core.Ref) core.Node {
	failed := func() bool { return a.activeCall.Get().Phase == state.CallFailed }
	visible := func() bool {
		if a.detachedChat() || !a.isSinglePane() || a.activePane.Get() != paneChat {
			return false
		}
		st := a.activeCall.Get()
		if !st.Active() && st.Phase != state.CallFailed {
			return false
		}
		return a.stagePane() == nil && a.activeChat.Get() == &a.ChatPane
	}
	animateLayoutOnToggle(cx, layoutScope, visible, a.dockLayoutGuard, motionSurfaceLayoutAnim)
	return core.Show{
		When: visible,
		Then: a.callContent(func(cx *core.Scope) core.Node { return a.compactCallStrip(cx, failed) }),
	}
}

func (a *App) sidebarCallDock(cx *core.Scope, failed func() bool) core.Node {
	return core.View{
		TestID: "call-bar",
		Style: core.Style{
			FlexShrink:  core.NoShrink,
			Padding:     kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 10)),
			Gap:         kit.Pt(cx, 8),
			Borders:     core.Edges{Top: 1},
			BorderColor: theme.ColorHairline,
			Background:  theme.ColorSidebar,
		},
		Children: []core.Node{
			// Top row: signal status trigger + room/status summary + quiet notices trigger.
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 4)},
				Children: []core.Node{
					a.callStatsHost().Button(cx, core.PlaceTop, core.AlignStart, "call-dock-stats"),
					core.View{
						LabelFunc: func() string { return locales.CallReturn(cx) },
						Tooltip:   kit.Tooltip(func() string { return locales.CallReturn(cx) }),
						OnPress:   a.callReturnPress(cx),
						Style: core.Style{
							FlexGrow: 1, MinWidth: core.Pt(0),
							Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8),
							Padding: kit.EdgesXY(kit.Pt(cx, 6), kit.Pt(cx, 4)), CornerRadius: kit.Pt(cx, 7), Cursor: core.CursorPointer,
							Hover: &core.Style{Background: theme.ColorHover}, Active: &core.Style{Background: theme.ColorActive},
						},
						Children: []core.Node{
							core.View{
								Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 1},
								Children: []core.Node{
									core.Text{
										ContentFunc: func() string { return a.activeCall.Get().RoomName },
										MaxLines:    1,
										Style:       core.Style{FontSize: kit.Pt(cx, 13.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
									},
									core.Text{
										TestID:      "call-bar-status",
										ContentFunc: func() string { return a.callStatusText(locales.For(cx)) },
										MaxLines:    2,
										StyleFunc: func() core.Style {
											p := a.roles()
											c := p.TextMuted
											if failed() {
												c = p.Danger
											}
											return core.Style{FontSize: kit.Pt(cx, 12), Color: c}
										},
									},
								},
							},
						},
					},
					a.callNoticesButton(cx, "call-dock-notices"),
				},
			},
			// Optional borderless mini stream preview when browsing another room during video/screen share.
			core.Show{
				When: func() bool { return a.presentation.target.Get() == sidebarDock },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						TestID:    "call-dock-preview",
						LabelFunc: func() string { return locales.CallShowStage(cx) },
						OnPress:   a.callReturnPress(cx),
						Style: core.Style{
							Height:       core.Pt(kit.Pt(cx, 112)),
							CornerRadius: kit.Pt(cx, 8),
							Overflow:     core.Hidden,
							Background:   theme.ColorRail,
							Cursor:       core.CursorPointer,
						},
						Children: []core.Node{
							core.Dynamic(func(cx *core.Scope) core.Node {
								return a.renderCallStreamSurface(cx, a.callPrimaryStream.Get(), sidebarDock, rtc.VideoDemand{Kind: rtc.VideoPresentationDock, MaxWidth: 480, MaxHeight: 270})
							}),
						},
					}
				},
			},
			// Bottom row: failure dismiss or flat monochrome controls.
			core.Show{
				When: failed,
				Then: func(cx *core.Scope) core.Node {
					instance := a.activeCall.GetUntracked().InstanceID
					return core.View{
						Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd},
						Children: []core.Node{
							kit.CompactButton(cx, func() string { return locales.CallDismiss(cx) }, kit.ButtonRegular, func() { a.calls.Dismiss(instance) }),
						},
					}
				},
				Else: a.callDockControls,
			},
		},
	}
}

func (a *App) compactCallStrip(cx *core.Scope, failed func() bool) core.Node {
	return core.View{
		TestID: "call-bar",
		Style: core.Style{
			FlexShrink:  core.NoShrink,
			Direction:   core.Row,
			AlignItems:  core.AlignCenter,
			Gap:         kit.Pt(cx, 6),
			Padding:     kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 8)),
			Borders:     core.Edges{Bottom: 1},
			BorderColor: theme.ColorHairline,
			Background:  theme.ColorSidebar,
		},
		Children: []core.Node{
			a.callStatsHost().Button(cx, core.PlaceBottom, core.AlignStart, "call-compact-stats"),
			core.View{
				LabelFunc: func() string { return locales.CallReturn(cx) },
				OnPress:   a.callReturnPress(cx),
				Style: core.Style{
					FlexGrow: 1, MinWidth: core.Pt(0),
					Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8),
					Padding: kit.EdgesXY(kit.Pt(cx, 4), kit.Pt(cx, 2)), CornerRadius: kit.Pt(cx, 7), Cursor: core.CursorPointer,
					Hover: &core.Style{Background: theme.ColorHover},
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 1},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return a.activeCall.Get().RoomName },
								MaxLines:    1,
								Style:       core.Style{FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
							},
							core.Text{
								TestID:      "call-bar-status",
								ContentFunc: func() string { return a.callStatusText(locales.For(cx)) },
								MaxLines:    1,
								StyleFunc: func() core.Style {
									p := a.roles()
									c := p.TextMuted
									if failed() {
										c = p.Danger
									}
									return core.Style{FontSize: kit.Pt(cx, 11.5), Color: c}
								},
							},
						},
					},
				},
			},
			core.Show{
				When: failed,
				Then: func(cx *core.Scope) core.Node {
					instance := a.activeCall.GetUntracked().InstanceID
					return kit.CompactButton(cx, func() string { return locales.CallDismiss(cx) }, kit.ButtonRegular, func() { a.calls.Dismiss(instance) })
				},
				Else: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 4), FlexShrink: core.NoShrink},
						Children: []core.Node{
							a.callNoticesButton(cx, "call-compact-notices"),
							core.Show{
								When: func() bool { return a.activeCall.Get().ScreenSharing || a.activeCall.Get().ScreenPending },
								Then: a.callStopSharingButton,
							},
							a.callMicButton(cx),
							a.callLeaveIconButton(cx, "call-compact-leave"),
						},
					}
				},
			},
		},
	}
}
