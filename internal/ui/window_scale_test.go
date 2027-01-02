// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/ui/kit"
)

func TestWindowScaleAndTheme(t *testing.T) {
	t.Parallel()
	prefs := config.DefaultPreferences()
	prefs.Appearance = config.AppearanceSystem
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, prefs), nil)
	var main, other *core.Scope
	probe := func(cx *core.Scope) core.Node {
		a.bindUIEnv(cx, &verticalBar{})
		return core.View{TestID: "probe", StyleFunc: func() core.Style {
			return core.Style{Height: core.Pt(kit.Pt(cx, 100)), Background: kit.Roles(cx).View}
		}}
	}
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.initPrefs(cx)
		nsgo.SetMainView(cx, func(cx *core.Scope) core.Node {
			main = cx
			return probe(cx)
		})
		desktop.OpenWindow(cx, desktop.WindowOptions{Title: "Other", Width: 412, Height: 840}, func(cx *core.Scope) core.Node {
			other = cx
			return probe(cx)
		})
	}, nsgotest.Size(1080, 720), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	window := app.Surface("title:Other")
	// Simulate phone scaling in one surface while both share the desktop app's preferences.
	app.SetWindowEnvironment("Other", func(env *core.Environment) {
		env.OS, env.Idiom = core.OSIOS, core.IdiomPhone
		env.Dark = true
	})
	if main.Env().Window().Width != 1080 || other.Env().Window().Width != 412 {
		t.Fatalf("sizes: main %v, other %v", main.Env().Window(), other.Env().Window())
	}
	if kit.Roles(main).View == kit.Roles(other).View || main.Palette().Background != kit.Roles(main).View || other.Palette().Background != kit.Roles(other).View {
		t.Fatalf("themes: main %v (%v), other %v (%v)", main.Palette().Background, kit.Roles(main).View, other.Palette().Background, kit.Roles(other).View)
	}
	mainRoles, otherRoles := kit.Roles(main), kit.Roles(other)
	app.SetWindowEnvironment("Other", func(env *core.Environment) { env.IncreaseContrast = true })
	if kit.Roles(main) != mainRoles || kit.Roles(other) == otherRoles {
		t.Fatal("contrast change should update only the second window's roles")
	}
	check := func(mainH, otherH core.Points) {
		t.Helper()
		app.Settle()
		if got := app.Find("id:probe").Frame.Size.Height; !near(got, mainH) {
			t.Errorf("main height %v, want %v", got, mainH)
		}
		if got := window.Find("id:probe").Frame.Size.Height; !near(got, otherH) {
			t.Errorf("other height %v, want %v", got, otherH)
		}
		other.Run(func() {
			if got := kit.Pt(main, 100); !near(got, mainH) {
				t.Errorf("main height from other window %v, want %v", got, mainH)
			}
		})
	}
	check(100, 110)
	a.setInterfaceScale(80)
	check(80, 88)
	a.setInterfaceScale(150)
	check(150, 165)
	window.Resize(320, 840)
	check(150, 150)
	window.Resize(412, 840)
	check(150, 165)
	app.SetWindowEnvironment("Other", func(env *core.Environment) {
		env.VerticalBarEdge = core.VerticalBarTrailing
		env.SafeArea.Right = 412 - 320
	})
	check(150, 150)
	window.Close()
	if got := kit.Scale(main); got != 1.5 {
		t.Fatalf("main scale after closing other window = %v, want 1.5", got)
	}
}

func TestWindowScaleLayoutBoundaries(t *testing.T) {
	t.Parallel()
	for _, pct := range []int{80, 100, 150} {
		factor := float32(pct) / 100
		for _, tc := range []struct {
			width     core.Points
			below, at layoutMode
		}{
			{412, layoutMobile, layoutNarrow},
			{720, layoutNarrow, layoutHalf},
			{1080, layoutHalf, layoutFull},
		} {
			w := core.Points(math.Ceil(float64(tc.width) * float64(pct) / 100))
			below, at := layoutModeForWidth(factor, w-1), layoutModeForWidth(factor, w)
			if below != tc.below || at != tc.at {
				t.Errorf("%d%% at %v: %v -> %v, want %v -> %v", pct, w, below, at, tc.below, tc.at)
			}
		}
	}
}
