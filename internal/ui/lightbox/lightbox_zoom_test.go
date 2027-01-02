// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/ui/kit"
)

func TestLightboxOriginalArrivingInFlight(t *testing.T) {
	t.Parallel()
	preview := image.NewRGBA(image.Rect(0, 0, 40, 20))
	original := image.NewRGBA(image.Rect(0, 0, 400, 200))
	var pixels *core.Signal[*image.RGBA]
	var progress *core.AnimatedValue
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pixels = core.NewSignal(cx, preview)
		progress = core.NewAnimatedValue(cx, 0)
		f := &lightboxFlight{
			src:   core.ImageSource{Pixels: preview, Version: 1},
			thumb: core.Bounds{Size: core.Size{Width: 40, Height: 20}},
			image: core.Bounds{Size: core.Size{Width: 400, Height: 200}},
		}
		z := &lightboxZoom{
			PopupZoom: kit.PopupZoom{Progress: progress, Closing: core.NewSignal(cx, false)},
			flight:    core.NewSignal(cx, f),
			pixels:    func() (*image.RGBA, uint64) { return pixels.Get(), 1 },
		}
		return core.Group{
			core.View{TestID: "stage", StyleFunc: func() core.Style {
				opacity, fade := z.StageOpacity()
				return core.Style{Width: core.Pt(400), Height: core.Pt(200), Opacity: opacity, Animated: &core.AnimatedStyle{Opacity: fade}}
			}}, z.Layer(),
		}
	}, nsgotest.Size(600, 400), nsgotest.ManualFrames())
	app.Advance(16 * time.Millisecond)
	app.Post(func() { progress.Set(0.6) })
	app.Advance(0)
	before := app.Find("id:lightbox-zoom").WindowFrame()
	app.Post(func() { pixels.Set(original) })
	app.Advance(0)
	if got := app.Find("id:lightbox-zoom").WindowFrame(); got != before {
		t.Fatalf("original changed the flight: %+v -> %+v", before, got)
	}
	for _, tc := range []struct {
		at             float64
		stage, preview float32
	}{
		{0.6, 0, 1}, {0.97, 0.5, 1}, {0.99, 1, 0.5}, {1, 1, 0},
	} {
		app.Post(func() { progress.Set(tc.at) })
		app.Advance(0)
		stage, flight := app.Animated("id:stage").Opacity, app.Animated("id:lightbox-zoom").Opacity
		if math.Abs(float64(stage-tc.stage)) > 0.001 || math.Abs(float64(flight-tc.preview)) > 0.001 {
			t.Fatalf("at %.2f: stage/preview opacity %.3f/%.3f, want %.3f/%.3f", tc.at, stage, flight, tc.stage, tc.preview)
		}
	}
}

func TestContainBoundsCentersPicture(t *testing.T) {
	t.Parallel()
	box := core.Bounds{Origin: core.Point{X: 10, Y: 20}, Size: core.Size{Width: 200, Height: 100}}
	got := ContainBounds(40, 40, box)
	want := core.Bounds{Origin: core.Point{X: 60, Y: 20}, Size: core.Size{Width: 100, Height: 100}}
	if got != want {
		t.Fatalf("containBounds = %+v, want %+v", got, want)
	}
}
