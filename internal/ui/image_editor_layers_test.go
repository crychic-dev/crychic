// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/state"
)

func TestImageEditorLayerGestureCropAndExport(t *testing.T) {
	t.Parallel()
	original := image.NewRGBA(image.Rect(0, 0, 200, 100))
	e := newImageEditor(original)
	ink := image.NewRGBA(image.Rect(0, 0, 20, 10))
	draw.Draw(ink, ink.Rect, image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	e.putLayer(-1, editorLayer{pixels: ink, text: "alice", scale: 1})
	d := imageDisplay{size: original.Rect.Size(), frame: core.Bounds{Origin: core.Point{X: 10, Y: 40}, Size: core.Size{Width: 400, Height: 200}}}
	e.pan(core.GestureBegan, core.Point{X: 216, Y: 140}, d)
	e.pan(core.GestureChanged, core.Point{X: 250, Y: 160}, d)
	e.pan(core.GestureEnded, core.Point{X: 296, Y: 180}, d)
	if l := e.layers[0]; l.x != 140 || l.y != 70 || len(e.history) != 2 {
		t.Fatalf("drag = %+v, steps %d", l, len(e.history))
	}
	e.transformLayer(2, math.Pi/2)
	if e.layerAt(140, 88) != 0 || e.layerAt(158, 70) != -1 {
		t.Fatal("hit test ignored rotation or scale")
	}
	before := e.flatten()
	e.rotate(true)
	e.crop = image.Rect(25, 110, 70, 170)
	e.applyCrop()
	target, err := e.export(&lightboxTarget{})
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
	if !bytes.Equal(before.Pix, e.flatten().Pix) {
		t.Fatal("undo crop + rotate lost the layer")
	}
	e.undo()
	e.undo()
	if e.layers[0].x != 100 || e.layers[0].scale != 1 {
		t.Fatalf("undo drag: %+v", e.layers)
	}
	e.removeLayer()
	if len(e.layers) != 0 || e.flatten() != original {
		t.Fatal("delete modified base image")
	}
	e.undo()
	if e.layers[0].pixels != ink || e.undoBytes != 0 {
		t.Fatal("undo delete lost bitmap or leaked budget")
	}
	e.undo()
	if len(e.layers) != 0 || !bytes.Equal(original.Pix, make([]byte, len(original.Pix))) {
		t.Fatal("layer leaked into original")
	}
}

func TestImageEditorLayerCancelAndUndoBudget(t *testing.T) {
	t.Parallel()
	e := newImageEditor(image.NewRGBA(image.Rect(0, 0, 80, 80)))
	l := editorLayer{pixels: image.NewRGBA(image.Rect(0, 0, 8, 8)), scale: 1}
	e.putLayer(-1, l)
	e.panLayer(core.GestureBegan, image.Pt(40, 40))
	e.panLayer(core.GestureChanged, image.Pt(52, 46))
	e.panLayer(core.GestureCancelled, image.Point{})
	if e.layers[0].x != 40 || e.layers[0].y != 40 || len(e.history) != 1 {
		t.Fatal("cancelled drag changed layer or history")
	}
	e.undoBudget = len(l.pixels.Pix) - 1
	e.removeLayer()
	if e.undoBytes != 0 || len(e.history) != 0 {
		t.Fatal("removed layer retained beyond history budget")
	}
}

func startLayerEditor(t *testing.T, opts ...nsgotest.Option) (*App, *nsgotest.App) {
	t.Helper()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), state.NewStore())
	app := nsgotest.Start(t, a.Root, append([]nsgotest.Option{nsgotest.Size(800, 640)}, opts...)...)
	data, err := encodeTestPNG(t, image.NewRGBA(image.Rect(0, 0, 400, 300)))
	if err != nil {
		t.Fatal(err)
	}
	a.lightbox.Set(&lightboxTarget{Data: data, DataKey: "alice", Filename: "alice.png", MIME: "image/png", RoomID: "!photo:example.org"})
	app.WaitFor("label:Edit image", 2*time.Second)
	app.Press("label:Edit image")
	return a, app
}

func TestImageEditorAndroidTextTool(t *testing.T) {
	t.Parallel()
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US"}
	_, app := startLayerEditor(t, nsgotest.Environment(env), nsgotest.Size(360, 740))
	if app.Exists("label:Text") {
		t.Fatal("text offered without an offscreen player")
	}
	env.CanRenderDrawings = true
	app.SetEnvironment(env)
	app.Press("label:Text")
	app.Find("id:image-editor-input")
}

func TestImageEditorNativeTextExport(t *testing.T) {
	t.Parallel()
	engine := nsgotest.PlatformTextEngine()
	if engine == nil {
		t.Skip("nsgo platform text engine unavailable")
	}
	a, app := startLayerEditor(t, nsgotest.TextEngine(engine))
	app.Press("label:Text")
	app.Type("id:image-editor-input", "alice こんにちは 你好")
	app.Press("id:image-editor-apply")
	app.WaitFor("id:image-editor-layers", 2*time.Second)
	app.Advance(time.Second)
	app.Press("text:Done")
	img, err := png.Decode(bytes.NewReader(a.lightbox.Get().Data))
	if err != nil {
		t.Fatal(err)
	}
	var left, right bool
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				left = left || x < 180
				right = right || x > 220
			}
		}
	}
	if !left || !right {
		t.Fatal("export missing text ink")
	}
}

func TestImageEditorTextLayer(t *testing.T) {
	t.Parallel()
	t.Run("desktop", func(t *testing.T) { testImageEditorTextLayer(t) })
	t.Run("android", func(t *testing.T) {
		env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US"}
		testImageEditorTextLayer(t, nsgotest.Environment(env), nsgotest.Size(360, 740))
	})
}

func testImageEditorTextLayer(t *testing.T, opts ...nsgotest.Option) {
	t.Helper()
	var rendered []string
	renderer := nsgotest.DrawingRenderer(func(d *core.Drawing, size core.Size, scale float64) (*image.RGBA, error) {
		for i := range d.Ops {
			if s := d.OpText(&d.Ops[i]); s != "" {
				rendered = append(rendered, s)
			}
		}
		ink := image.NewRGBA(image.Rect(0, 0, 80, 20))
		draw.Draw(ink, ink.Rect, image.NewUniform(color.RGBA{G: 255, A: 255}), image.Point{}, draw.Src)
		return ink, nil
	})
	a, app := startLayerEditor(t, append(opts, renderer)...)
	app.Press("label:Text")
	app.Type("id:image-editor-input", "你好あ")
	app.Press("id:image-editor-apply")
	app.Advance(time.Second)
	app.Find("id:image-editor-layers")
	app.Press("id:lightbox-picture")
	app.Type("id:image-editor-input", "한글")
	app.Press("id:image-editor-apply")
	app.Advance(time.Second)
	if len(rendered) != 2 || rendered[0] != "你好あ" || rendered[1] != "你好あ한글" {
		t.Fatalf("rendered text: %q", rendered)
	}
	app.Pinch("id:image-editor-viewport", 1, 2, 2)
	width := app.Find("id:lightbox-picture").Frame.Size.Width
	app.Pan("id:image-editor-viewport", core.Point{}, core.Point{X: width / 4}, core.Point{X: width / 2})
	app.Press("label:Enlarge")
	app.Press("label:Rotate right")
	app.Press("label:Delete")
	if len(app.Query("id:image-editor-layers")) != 0 {
		t.Fatal("failed to remove only layer")
	}
	app.Press("label:Undo")
	app.Press("text:Done")
	decoded, err := png.Decode(bytes.NewReader(a.lightbox.Get().Data))
	if err != nil {
		t.Fatal(err)
	}
	if _, g, _, _ := decoded.At(300, 150).RGBA(); g != 65535 || decoded.Bounds() != image.Rect(0, 0, 400, 300) {
		t.Fatal("lightbox did not export layer over original canvas")
	}
}
