// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/theme"
)

func TestAdwStandaloneColors(t *testing.T) {
	t.Parallel()
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		roles := Roles(cx)
		button := IconButton(cx, lucide.Copy, nil, nil, nil)
		row := MenuSplitRow(cx, lucide.Copy, nil, false, nil, lucide.Plus, nil, false, nil).(core.View)
		secondary := row.Children[2].(base.MenuItem).Children[0].(core.Icon)
		sw := Switch(cx, nil, nil, nil, nil).(base.Switch)
		check := func(name string, color, want core.Color) {
			t.Helper()
			if got := cx.ResolveColor(color); got != want {
				t.Errorf("%s = %#x, want %#x", name, got, want)
			}
		}
		check("idle button icon", button.Style.Color, roles.TextSecondary)
		check("secondary action icon", secondary.Style.Color, roles.TextSecondary)
		check("popup shadow", MenuPopupStyle(cx).Shadows[0].Color, roles.Shadow)
		check("switch thumb shadow", sw.ThumbStyleFunc().Shadows[0].Color, roles.Shadow)
		return core.Group{button, row, sw}
	})
}

func TestAdwCloseButtonNeutral(t *testing.T) {
	t.Parallel()
	var roles theme.Roles
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		roles = Roles(cx)
		return CloseButton(cx, func() {})
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Locale: "en-US"}))
	const closeButton = "label:Close"
	check := func(want core.Color) {
		t.Helper()
		app.Advance(MotionMicro)
		if got := app.Find(closeButton).Style.Background; got != want {
			t.Fatalf("close background = %#x, want %#x", got, want)
		}
	}
	check(roles.Fill)
	app.Hover(closeButton)
	check(roles.Hover.Over(roles.Fill))
	app.PressDown(closeButton)
	check(roles.Active.Over(roles.Fill))
	app.PressUp(closeButton)
}

func TestAdwColorsFollowInstalledTheme(t *testing.T) {
	t.Parallel()
	cx := core.NewRoot(core.RootOptions{})
	defer cx.Dispose()
	roles := Roles(cx)
	cx.SetTheme(theme.Theme(roles, roles))
	button := IconButton(cx, lucide.Copy, nil, nil, nil)
	popup := MenuPopupStyle(cx)

	roles.TextSecondary, roles.Shadow = core.RGB(0x123456), core.Transparent
	cx.SetTheme(theme.Theme(roles, roles))
	if got := cx.ResolveColor(button.Style.Color); got != roles.TextSecondary {
		t.Errorf("icon after theme change = %#x, want %#x", got, roles.TextSecondary)
	}
	if got := cx.ResolveColor(popup.Shadows[0].Color); got != roles.Shadow {
		t.Errorf("shadow after theme change = %#x, want %#x", got, roles.Shadow)
	}
}

func TestAdwButtonsFaceFillsBounds(t *testing.T) {
	t.Parallel()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{
			Style: core.Style{Direction: core.Column, AlignItems: core.AlignStart, Gap: 12},
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, Gap: 8},
					Children: []core.Node{
						WithTestID(CompactButton(cx, func() string { return "Mention" }, ButtonRegular, func() {}), "compact-a"),
						WithTestID(CompactButton(cx, func() string { return "Direct Message" }, ButtonSuggested, func() {}), "compact-b"),
					},
				},
				WithTestID(PillButton(cx, func() string { return "Accept" }, ButtonSuggested, func() {}), "pill"),
			},
		}
	}, nsgotest.Size(480, 200))

	for _, id := range []string{"id:compact-a", "id:compact-b", "id:pill"} {
		btn := app.Find(id)
		if len(btn.Children) != 1 {
			t.Fatalf("%s children = %d, want 1 face", id, len(btn.Children))
		}
		face := btn.Children[0]
		if face.Frame.Origin.X != 0 || face.Frame.Origin.Y != 0 || face.Frame.Size != btn.Frame.Size {
			t.Fatalf("%s face = %+v, want origin (0,0) and size %+v", id, face.Frame, btn.Frame.Size)
		}
	}
	aBtn := app.Find("id:compact-a")
	bBtn := app.Find("id:compact-b")
	if gap := bBtn.Frame.Origin.X - (aBtn.Frame.Origin.X + aBtn.Frame.Size.Width); gap != 8 {
		t.Fatalf("gap between compact buttons = %v, want 8", gap)
	}
}
