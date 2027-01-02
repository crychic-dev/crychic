// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package login

import (
	"github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/locales"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// deviceCodeStep shows the code the user approves on another device while the
// login waits for that approval.
func (host Host) DeviceCodeStep(cx *core.Scope, code mxmodel.DeviceCode, onCancel func()) core.Node {
	return host.Step(cx, func() string { return locales.LoginWithAnotherDevice(cx) }, kit.Pt(cx, 24),
		func() string { return locales.LoginDeviceCodeDesc(cx) },
		core.View{
			Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 12)},
			Children: []core.Node{
				host.QRCode(cx, []byte(code.ApprovalURL), func() string { return locales.LoginDeviceCodeQRLabel(cx) }, kit.Pt(cx, 200)),
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)},
					Children: []core.Node{
						core.Text{
							Content:    code.UserCode,
							Selectable: core.SelectableOn,
							StyleFunc: func() core.Style {
								return core.Style{FontFamily: kit.EnvFor(cx).MonoFontFamily(), FontSize: kit.Pt(cx, 22), FontWeight: core.FontWeightBold, Color: kit.Roles(cx).Text}
							},
						},
						kit.CopyButton(cx, func() string { return locales.LoginCopyCode(cx) }, func() {
							cx.SetClipboard(code.UserCode)
							host.Toast(locales.LoginCopiedCode(cx))
						}),
					},
				},
				core.View{
					Tooltip: kit.Tooltip(func() string { return locales.LoginOpenInBrowser(cx) }),
					OnPress: func(core.PressEvent) { cx.OpenURL(code.VerificationURI, nil) },
					Style:   core.Style{Cursor: core.CursorPointer},
					Children: []core.Node{
						core.Text{
							Content: code.VerificationURI,
							Style:   core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorAccent, TextDecoration: core.TextDecorationUnderline, TextAlign: core.TextAlignCenter},
						},
					},
				},
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8), Margin: core.Edges{Top: kit.Pt(cx, 4)}},
					Children: []core.Node{
						nsui.Spinner{Size: kit.Pt(cx, 14), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return kit.Roles(cx).Accent }},
						core.Text{
							ContentFunc: func() string { return locales.LoginWaitingApproval(cx) },
							Style:       core.Style{FontSize: kit.Pt(cx, 12.5), Color: theme.ColorTextMuted},
						},
					},
				},
			},
		},
		kit.PillButton(cx, func() string { return locales.LoginOpenOnThisDevice(cx) }, kit.ButtonRegular, func() {
			cx.OpenURL(code.ApprovalURL, nil)
		}),
		kit.CompactButton(cx, func() string { return locales.CommonCancel(cx) }, kit.ButtonFlat, onCancel),
	)
}
