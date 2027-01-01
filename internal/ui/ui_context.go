// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/theme"
)

// Keep the reads lazy so the consuming widget tracks theme and font changes.
type uiEnv struct {
	Scale             func() float32
	FontFamily        func() string
	Roles             func() theme.Roles
	OverlayFontFamily func() string
	MonoFontFamily    func() string
}

func (a *App) bindUIEnv(cx *core.Scope, bar *verticalBar) uiEnv {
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
	ui := uiEnv{
		Scale:             scale.Get,
		Roles:             roles.Get,
		FontFamily:        a.effectiveUIFontFamily,
		OverlayFontFamily: a.effectiveUIFontFamilyOverride,
		MonoFontFamily:    a.effectiveMonoFontFamily,
	}
	provideUIEnv(cx, ui)
	return ui
}

var uiEnvKey = core.NewKey("crychic.ui-env", uiEnv{})

func provideUIEnv(cx *core.Scope, env uiEnv) {
	uiEnvKey.Provide(cx, env)
}

func uiEnvFor(cx *core.Scope) uiEnv {
	if cx == nil {
		return uiEnv{}
	}
	// Key.Use starts at the running owner, which can belong to another window.
	var env uiEnv
	cx.Run(func() { env = uiEnvKey.Use(cx) })
	return env
}

func uiRoles(cx *core.Scope) theme.Roles {
	if roles := uiEnvFor(cx).Roles; roles != nil {
		return roles()
	}
	dark := cx == nil || cx.Dark()
	return RolesFor(theme.Builtin.Lookup("", dark), theme.Look{})
}

// For custom palette entries keyed by role name, keep the token deferred
// without subscribing the widget builder. Standalone scopes can lack the entry.
func uiNamedColor(cx *core.Scope, slot theme.RoleSlot) core.Color {
	if cx != nil {
		name := theme.RoleSlotName(slot)
		if _, ok := core.Untracked(cx, cx.Palette).Colors[name]; ok {
			return core.ThemeColor(name)
		}
	}
	return uiRoles(cx).Color(slot)
}

func uiOverlayFontFamily(cx *core.Scope) string {
	if family := uiEnvFor(cx).OverlayFontFamily; family != nil {
		return family()
	}
	return ""
}

func uiMonoFontFamily(cx *core.Scope) string {
	if family := uiEnvFor(cx).MonoFontFamily; family != nil {
		return family()
	}
	return "monospace"
}
