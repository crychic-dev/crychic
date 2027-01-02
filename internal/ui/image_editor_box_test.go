// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestImageEditorContextMenu(t *testing.T) {
	t.Parallel()
	renderer := nsgotest.DrawingRenderer(func(d *core.Drawing, size core.Size, scale float64) (*image.RGBA, error) {
		ink := image.NewRGBA(image.Rect(0, 0, 80, 20))
		draw.Draw(ink, ink.Rect, image.NewUniform(color.RGBA{G: 255, A: 255}), image.Point{}, draw.Src)
		return ink, nil
	})
	_, app := startLayerEditor(t, renderer)

	// Right-click on empty edit canvas: shows editor canvas actions, not viewing actions.
	app.RightClick("id:image-editor-viewport")
	app.Advance(time.Second)
	for _, want := range []string{`role:menuitem >> text:"Text"`, `role:menuitem >> text:"Sticker"`, `role:menuitem >> text:"Crop"`, `role:menuitem >> text:"Rotate left"`, `role:menuitem >> text:"Rotate right"`} {
		app.Find(want)
	}
	if app.Exists(`role:menuitem >> text:"Delete"`) || app.Exists(`role:menuitem >> text:"Copy Image"`) {
		t.Fatal("empty edit canvas context menu showed layer delete or viewing copy action")
	}
	app.Key("escape")
	app.Advance(time.Second)

	// Add a text layer (centered on the viewport), then right-click on it.
	app.Press("label:Text")
	app.Type("id:image-editor-input", "hello")
	app.Press("id:image-editor-apply")
	app.Advance(time.Second)
	app.Find("id:image-editor-layers")

	app.RightClick("id:image-editor-viewport")
	app.Advance(time.Second)
	for _, want := range []string{
		`role:menuitem >> text:"Edit"`,
		`role:menuitem >> text:"Enlarge"`,
		`role:menuitem >> text:"Shrink"`,
		`role:menuitem >> text:"Rotate left"`,
		`role:menuitem >> text:"Rotate right"`,
		`role:menuitem >> text:"Delete"`,
	} {
		app.Find(want)
	}

	// Delete removes the text layer.
	app.Press(`role:menuitem >> text:"Delete"`)
	app.Advance(time.Second)
	if app.Exists("id:image-editor-layers") {
		t.Fatal("context menu Delete did not remove the text layer")
	}

	// In Crop mode with an active sub-rect, right-click offers Apply Crop and Clear.
	app.Press("label:Crop")
	app.Advance(0)
	pic := app.Find("id:lightbox-picture").Frame
	app.Pan("id:image-editor-viewport", core.Point{}, core.Point{X: pic.Size.Width * 0.4, Y: pic.Size.Height * 0.4})
	app.Advance(0)
	app.RightClick("id:image-editor-viewport")
	app.Advance(time.Second)
	app.Find(`role:menuitem >> text:"Apply Crop"`)
	app.Find(`role:menuitem >> text:"Clear"`)
	app.Press(`role:menuitem >> text:"Apply Crop"`)
	app.Advance(time.Second)
	app.Find("text:Done")
}
