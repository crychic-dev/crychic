// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMotionPresetsDirectionAndRestraint(t *testing.T) {
	t.Parallel()
	menuAbove := MenuEnterStyle(nil, MotionFromAbove)
	menuBelow := MenuEnterStyle(nil, MotionFromBelow)
	menuExit := MenuExitStyle()

	if menuAbove.Transform.TranslateY >= 0 || menuBelow.Transform.TranslateY <= 0 {
		t.Fatalf("menu enter translateY = (%v, %v), want negative from above and positive from below",
			menuAbove.Transform.TranslateY, menuBelow.Transform.TranslateY)
	}
	if menuExit.Transform.Scale <= menuAbove.Transform.Scale || menuExit.Transform.Scale >= 1 {
		t.Fatalf("menu exit scale = %v, want strictly between enter (%v) and 1",
			menuExit.Transform.Scale, menuAbove.Transform.Scale)
	}
	if menuExit.Transform.TranslateY != 0 {
		t.Fatalf("menu exit translateY = %v, want 0", menuExit.Transform.TranslateY)
	}

	popAbove := PopoverEnterStyle(nil, MotionFromAbove)
	popBelow := PopoverEnterStyle(nil, MotionFromBelow)
	popExit := PopoverExitStyle()

	if popAbove.Transform.TranslateY >= 0 || popBelow.Transform.TranslateY <= 0 {
		t.Fatalf("popover enter translateY = (%v, %v), want negative from above and positive from below",
			popAbove.Transform.TranslateY, popBelow.Transform.TranslateY)
	}
	if popExit.Transform.Scale <= popAbove.Transform.Scale || popExit.Transform.Scale >= 1 {
		t.Fatalf("popover exit scale = %v, want strictly between enter (%v) and 1",
			popExit.Transform.Scale, popAbove.Transform.Scale)
	}
}

func TestToggleGroupThumbMatchIDAndMobileHaptic(t *testing.T) {
	t.Parallel()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		src := core.NewSignal(cx, 0)
		return core.Group{
			ToggleGroup(cx,
				ToggleOption{Label: "First", Active: func() bool { return src.Get() == 0 }, OnPress: func() { src.Set(0) }},
				ToggleOption{Label: "Second", Active: func() bool { return src.Get() == 1 }, OnPress: func() { src.Set(1) }},
			),
			core.View{TestID: "sibling", StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(core.Points(40 + 40*src.Get())), Height: core.Pt(8)}
			}},
		}
	}, nsgotest.Size(320, 80), nsgotest.ManualFrames(), nsgotest.Environment(core.Environment{OS: core.OSAndroid, Locale: "en-US"}))
	app.Advance(time.Second)

	app.Press("text:Second")
	app.Advance(20 * time.Millisecond)
	if app.LayoutAnimation == nil || app.LayoutAnimation.Update == nil || app.LayoutAnimation.Update.Curve != core.LayoutSpring {
		t.Fatalf("toggle group LayoutAnimation = %+v, want LayoutSpring Update", app.LayoutAnimation)
	}
	thumb := app.Find("role:radio Second").Children[0]
	if thumb.ShownFrame.Origin.X >= thumb.Frame.Origin.X {
		t.Fatalf("toggle thumb did not glide right: shown=%v frame=%v", thumb.ShownFrame, thumb.Frame)
	}
	sibling := app.Find("id:sibling")
	if sibling.Frame.Size.Width != 80 || sibling.ShownFrame != sibling.Frame {
		t.Fatalf("toggle sibling did not snap: shown=%v frame=%v", sibling.ShownFrame, sibling.Frame)
	}
	wantHaptics := []core.Haptic{core.HapticSelection}
	if !slices.Equal(app.Haptics, wantHaptics) {
		t.Fatalf("haptics = %v, want %v", app.Haptics, wantHaptics)
	}
}
