// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/locales"
	"crychic/internal/matrix"

	"crychic/internal/theme"
)

// deviceCodeStep shows the code the user approves on another device while the
// login waits for that approval.
func (a *App) deviceCodeStep(cx *core.Scope, code matrix.DeviceCode, onCancel func()) core.Node {
	return a.verificationStep(cx, func() string { return locales.LoginWithAnotherDevice(cx) }, uiPt(cx, 24),
		func() string { return locales.LoginDeviceCodeDesc(cx) },
		core.View{
			Style: core.Style{AlignItems: core.AlignCenter, Gap: uiPt(cx, 12)},
			Children: []core.Node{
				a.qrCodeView(cx, []byte(code.ApprovalURL), func() string { return locales.LoginDeviceCodeQRLabel(cx) }, uiPt(cx, 200), nil),
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: uiPt(cx, 6)},
					Children: []core.Node{
						core.Text{
							Content:    code.UserCode,
							Selectable: core.SelectableOn,
							StyleFunc: func() core.Style {
								return core.Style{FontFamily: a.effectiveMonoFontFamily(), FontSize: uiPt(cx, 22), FontWeight: core.FontWeightBold, Color: a.roles().Text}
							},
						},
						a.adwCopyButton(cx, func() string { return locales.LoginCopyCode(cx) }, func() {
							cx.SetClipboard(code.UserCode)
							a.showToast(locales.LoginCopiedCode(cx))
						}),
					},
				},
				core.View{
					Tooltip: a.tooltipFunc(func() string { return locales.LoginOpenInBrowser(cx) }),
					OnPress: func(core.PressEvent) { cx.OpenURL(code.VerificationURI, nil) },
					Style:   core.Style{Cursor: core.CursorPointer},
					Children: []core.Node{
						core.Text{
							Content: code.VerificationURI,
							Style:   core.Style{FontSize: uiPt(cx, 13.5), Color: theme.ColorAccent, TextDecoration: core.TextDecorationUnderline, TextAlign: core.TextAlignCenter},
						},
					},
				},
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: uiPt(cx, 8), Margin: core.Edges{Top: uiPt(cx, 4)}},
					Children: []core.Node{
						nsui.Spinner{Size: uiPt(cx, 14), LineWidth: uiPt(cx, 2), Tint: func() core.Color { return a.roles().Accent }},
						core.Text{
							ContentFunc: func() string { return locales.LoginWaitingApproval(cx) },
							Style:       core.Style{FontSize: uiPt(cx, 12.5), Color: theme.ColorTextMuted},
						},
					},
				},
			},
		},
		a.adwPillButton(cx, func() string { return locales.LoginOpenOnThisDevice(cx) }, adwButtonRegular, func() {
			cx.OpenURL(code.ApprovalURL, nil)
		}),
		a.adwCompactButton(cx, func() string { return locales.CommonCancel(cx) }, adwButtonFlat, onCancel),
	)
}
