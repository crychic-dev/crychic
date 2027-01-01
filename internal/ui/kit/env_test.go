// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/theme"
)

func TestEnvScopedLookup(t *testing.T) {
	root := core.NewRoot(core.RootOptions{})
	defer root.Dispose()
	roles := core.NewSignal(root, theme.Roles{Accent: core.RGB(0x123456)})
	font := core.NewSignal(root, "Sans")
	ProvideEnv(root, Env{Roles: roles.Get, OverlayFontFamily: font.Get})

	child := root.Child()
	accent := core.NewMemo(child, func() core.Color { return Roles(child).Accent })
	family := core.NewMemo(child, func() string { return OverlayFontFamily(child) })
	if accent.Get() != roles.Get().Accent || family.Get() != "Sans" {
		t.Fatal("child did not inherit the root theme and overlay font")
	}
	roles.Set(theme.Roles{Accent: core.RGB(0xabcdef)})
	font.Set("Serif")
	if accent.Get() != roles.Get().Accent || family.Get() != "Serif" {
		t.Fatal("child did not track theme and overlay font changes")
	}
}

func TestEnvOverride(t *testing.T) {
	root := core.NewRoot(core.RootOptions{})
	defer root.Dispose()
	ProvideEnv(root, Env{OverlayFontFamily: func() string { return "Sans" }})
	child := root.Child()
	env := EnvFor(child)
	env.OverlayFontFamily = func() string { return "Serif" }
	ProvideEnv(child, env)

	if got := OverlayFontFamily(child.Child()); got != "Serif" {
		t.Fatalf("overridden overlay font = %q, want Serif", got)
	}
	if got := OverlayFontFamily(root.Child()); got != "Sans" {
		t.Fatalf("sibling overlay font = %q, want Sans", got)
	}
}

func TestEnvFallback(t *testing.T) {
	cx := core.NewRoot(core.RootOptions{})
	defer cx.Dispose()
	cx.SetSubtreeAppearance(core.AppearanceLight)
	if Roles(cx) != theme.Derive(theme.Builtin.Lookup("", false), theme.Look{}) {
		t.Error("unprovided scope did not use the default light theme")
	}
	if Roles(nil) != theme.Derive(theme.Builtin.Lookup("", true), theme.Look{}) {
		t.Error("nil scope did not use the default dark theme")
	}
	if OverlayFontFamily(cx) != "" || OverlayFontFamily(nil) != "" {
		t.Error("unprovided overlay font should inherit")
	}
}
