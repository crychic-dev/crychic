// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestImageEditorLayerGestureCropAndExport(t *testing.T) {
	t.Parallel()
	original := image.NewRGBA(image.Rect(0, 0, 200, 100))
	e := NewEditor(original)
	ink := image.NewRGBA(image.Rect(0, 0, 20, 10))
	draw.Draw(ink, ink.Rect, image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	e.PutLayer(-1, Layer{Pixels: ink, text: "alice", Scale: 1})
	d := imageDisplay{size: original.Rect.Size(), frame: core.Bounds{Origin: core.Point{X: 10, Y: 40}, Size: core.Size{Width: 400, Height: 200}}}
	e.pan(core.GestureBegan, core.Point{X: 216, Y: 140}, d)
	e.pan(core.GestureChanged, core.Point{X: 250, Y: 160}, d)
	e.pan(core.GestureEnded, core.Point{X: 296, Y: 180}, d)
	if l := e.Layers[0]; l.x != 140 || l.y != 70 || len(e.history) != 2 {
		t.Fatalf("drag = %+v, steps %d", l, len(e.history))
	}
	e.transformLayer(2, math.Pi/2)
	if e.layerAt(140, 88) != 0 || e.layerAt(158, 70) != -1 {
		t.Fatal("hit test ignored rotation or scale")
	}
	before := e.Flatten()
	e.Rotate(true)
	e.Crop = image.Rect(25, 110, 70, 170)
	e.ApplyCrop()
	target, err := e.Export(&Target{})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(target.Data))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 45, 60) {
		t.Fatal(decoded.Bounds())
	}
	for y := range 60 {
		for x := range 45 {
			if _, _, _, a := decoded.At(x, y).RGBA(); (a > 32767) != image.Pt(x, y).In(image.Rect(0, 20, 25, 40)) {
				t.Fatalf("export alpha at (%d,%d) = %d", x, y, a)
			}
		}
	}
	e.undo()
	e.undo()
	if !bytes.Equal(before.Pix, e.Flatten().Pix) {
		t.Fatal("undo crop + rotate lost the layer")
	}
	e.undo()
	e.undo()
	if e.Layers[0].x != 100 || e.Layers[0].Scale != 1 {
		t.Fatalf("undo drag: %+v", e.Layers)
	}
	e.removeLayer()
	if len(e.Layers) != 0 || e.Flatten() != original {
		t.Fatal("delete modified base image")
	}
	e.undo()
	if e.Layers[0].Pixels != ink || e.undoBytes != 0 {
		t.Fatal("undo delete lost bitmap or leaked budget")
	}
	e.undo()
	if len(e.Layers) != 0 || !bytes.Equal(original.Pix, make([]byte, len(original.Pix))) {
		t.Fatal("layer leaked into original")
	}
}

func TestImageEditorLayerCancelAndUndoBudget(t *testing.T) {
	t.Parallel()
	e := NewEditor(image.NewRGBA(image.Rect(0, 0, 80, 80)))
	l := Layer{Pixels: image.NewRGBA(image.Rect(0, 0, 8, 8)), Scale: 1}
	e.PutLayer(-1, l)
	e.panLayer(core.GestureBegan, image.Pt(40, 40))
	e.panLayer(core.GestureChanged, image.Pt(52, 46))
	e.panLayer(core.GestureCancelled, image.Point{})
	if e.Layers[0].x != 40 || e.Layers[0].y != 40 || len(e.history) != 1 {
		t.Fatal("cancelled drag changed layer or history")
	}
	e.undoBudget = len(l.Pixels.Pix) - 1
	e.removeLayer()
	if e.undoBytes != 0 || len(e.history) != 0 {
		t.Fatal("removed layer retained beyond history budget")
	}
}
