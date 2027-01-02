// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/theme"
)

// Keep the reads lazy so the consuming widget tracks theme and font changes.
type Env struct {
	Scale             func() float32
	FontFamily        func() string
	Roles             func() theme.Roles
	OverlayFontFamily func() string
	MonoFontFamily    func() string
	// ContextMenuOpened, when set, runs as a context menu opens, so that a
	// pending long press under it can end.
	ContextMenuOpened func()
}

var envKey = core.NewKey("crychic.ui-env", Env{})

func ProvideEnv(cx *core.Scope, env Env) {
	envKey.Provide(cx, env)
}

func EnvFor(cx *core.Scope) Env {
	if cx == nil {
		return Env{}
	}
	// Key.Use starts at the running owner, which can belong to another window.
	var env Env
	cx.Run(func() { env = envKey.Use(cx) })
	return env
}

func Roles(cx *core.Scope) theme.Roles {
	if roles := EnvFor(cx).Roles; roles != nil {
		return roles()
	}
	dark := cx == nil || cx.Dark()
	return RolesFor(theme.Builtin.Lookup("", dark), theme.Look{})
}

// For custom palette entries keyed by role name, keep the token deferred
// without subscribing the widget builder. Standalone scopes can lack the entry.
func NamedColor(cx *core.Scope, slot theme.RoleSlot) core.Color {
	if cx != nil {
		name := theme.RoleSlotName(slot)
		if _, ok := core.Untracked(cx, cx.Palette).Colors[name]; ok {
			return core.ThemeColor(name)
		}
	}
	return Roles(cx).Color(slot)
}

func OverlayFontFamily(cx *core.Scope) string {
	if family := EnvFor(cx).OverlayFontFamily; family != nil {
		return family()
	}
	return ""
}

func MonoFontFamily(cx *core.Scope) string {
	if family := EnvFor(cx).MonoFontFamily; family != nil {
		return family()
	}
	return "monospace"
}
