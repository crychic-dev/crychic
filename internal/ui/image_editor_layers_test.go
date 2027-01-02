// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/state"
	"crychic/internal/ui/lightbox"
)

func startLayerEditor(t *testing.T, opts ...nsgotest.Option) (*App, *nsgotest.App) {
	t.Helper()
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), state.NewStore())
	app := nsgotest.Start(t, a.Root, append([]nsgotest.Option{nsgotest.Size(800, 640)}, opts...)...)
	data, err := encodeTestPNG(t, image.NewRGBA(image.Rect(0, 0, 400, 300)))
	if err != nil {
		t.Fatal(err)
	}
	a.lightbox.Set(&lightbox.Target{Data: data, DataKey: "alice", Filename: "alice.png", MIME: "image/png", RoomID: "!photo:example.org"})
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
