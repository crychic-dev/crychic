// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func (a *App) bindUIEnv(cx *core.Scope, bar *verticalBar) kit.Env {
	bar.init(cx)
	env := cx.Env()
	scale := core.NewMemo(cx, func() float32 {
		return uiScaleForEnv(env.OS(), env.Idiom(), env.Window(), bar.taken(), a.interfaceScalePct())
	})
	look := core.NewMemo(cx, func() theme.Look { return a.look(cx) })
	roles := core.NewMemo(cx, func() theme.Roles {
		return theme.Derive(a.variant(cx, a.isDark(cx)), look.Get())
	})
	cx.Effect(func() { cx.SetTheme(BuildThemeFor(a.variant(cx, false), a.variant(cx, true), look.Get())) })
	ui := kit.Env{
		Scale:             scale.Get,
		Roles:             roles.Get,
		FontFamily:        a.effectiveUIFontFamily,
		OverlayFontFamily: a.effectiveUIFontFamilyOverride,
		MonoFontFamily:    a.effectiveMonoFontFamily,
		// The main pane; mountChatPane names the others.
		ContextMenuOpened: a.selection.cancelHold,
	}
	kit.ProvideEnv(cx, ui)
	return ui
}
