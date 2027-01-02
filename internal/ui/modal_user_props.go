// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func (a *App) openUserProperties(userID id.UserID) {
	if userID == "" {
		return
	}
	presentPopupWithLoading(a, "user-props", userID, func(cx *core.Scope, open func() bool, target func() id.UserID, dismiss func()) (kit.PopupSpec, loadingOverlaySpec) {
		source := core.NewSignal(cx, "")
		loadErr := core.NewSignal(cx, "")
		cx.Effect(func() {
			if !open() {
				return
			}
			uid := target()
			cx.Untrack(func() {
				source.Set("")
				loadErr.Set("")
				if uid == "" {
					return
				}
				svc := a.matrix
				kit.RunScopedOpResult(cx.Child(), kit.ScopedOpResultOptions[string]{
					CancelOnDispose: true,
					Work:            func(ctx context.Context) (string, error) { return a.getUserProperties(ctx, svc, uid) },
					OnDone: func(loaded string, err error) {
						if err != nil {
							loadErr.Set(a.inlineMatrixError(locales.For(cx), err))
							return
						}
						source.Set(loaded)
					},
				})
			})
		})
		loading := func() bool { return open() && target() != "" && source.Get() == "" && loadErr.Get() == "" }
		popup := kit.PopupSpec{
			TitleFunc:        func() string { return locales.ModalUserPropsTitle(cx) },
			Width:            kit.Pt(cx, 580),
			MaxHeight:        kit.Pt(cx, 560),
			MobileFullScreen: true,
			Body: []core.Node{
				core.Scroll{
					Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
					Children: []core.Node{
						core.Show{
							When: func() bool { return source.Get() != "" },
							Then: func(cx *core.Scope) core.Node {
								return core.View{
									Style:    core.Style{Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 16)}},
									Children: []core.Node{a.jsonSourceBlock(func() string { return source.Get() })},
								}
							},
							Else: func(cx *core.Scope) core.Node {
								return core.View{
									Style: core.Style{Padding: core.All(kit.Pt(cx, 32)), AlignItems: core.AlignCenter},
									Children: []core.Node{
										core.Text{
											ContentFunc: func() string { return loadErr.Get() },
											Style:       core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorDanger},
										},
									},
								}
							},
						},
					},
				},
			},
			Footer: []core.Node{
				kit.CompactButton(cx, func() string { return locales.ModalCopySource(cx) }, kit.ButtonRegular, func() {
					if j := source.Get(); j != "" {
						cx.SetClipboard(j)
						a.showToast(locales.SourceCopied(cx))
					}
				}),
				kit.CompactButton(cx, func() string { return locales.CommonClose(cx) }, kit.ButtonSuggested, dismiss),
			},
		}
		return popup, loadingOverlaySpec{
			When:     loading,
			Label:    func() string { return locales.ModalLoading(cx) },
			OnCancel: dismiss,
			TestID:   "user-props-loading",
		}
	})
}
