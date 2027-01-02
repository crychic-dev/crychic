// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/ui/lightbox"
)

func TestMobileLightboxRefitsPictureOnRotation(t *testing.T) {
	t.Parallel()
	env := mobileTestEnv()
	env.SafeArea = core.Edges{Top: 24, Bottom: 16}
	a, app := newMobileFullScreenTestApp(t, env, 320, 568, nil)
	a.lightbox.Set(&lightbox.Target{Data: zoomTestPNG(t, 800, 600), DataKey: "rotation", ReadOnly: true})
	stepUntil(t, app, "picture", func() bool { return app.Exists("id:lightbox-picture") })
	check := func(width, height core.Points) {
		t.Helper()
		settleMobileFullScreenDialog(t, app)
		stage := app.Find("id:lightbox-stage").WindowFrame()
		picture := app.Find("id:lightbox-picture").WindowFrame()
		if picture.Origin.X < 0 || picture.Origin.X+picture.Size.Width > width ||
			picture.Origin.Y < env.SafeArea.Top || picture.Origin.Y+picture.Size.Height > height-env.SafeArea.Bottom {
			t.Fatalf("picture %+v outside %vx%v safe area", picture, width, height)
		}
		if delta := picture.Size.Height - picture.Size.Width*3/4; delta < -1 || delta > 1 {
			t.Fatalf("picture lost its 4:3 aspect ratio: %+v", picture)
		}
		gapX := stage.Size.Width - picture.Size.Width
		gapY := stage.Size.Height - picture.Size.Height
		if min(gapX, gapY) < 0 || min(gapX, gapY) > 1 {
			t.Fatalf("picture %+v did not fill the available stage %+v", picture, stage)
		}
	}
	check(320, 568)
	app.Resize(568, 320)
	check(568, 320)
}
