// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTransformBoxCropHandlesAndMove(t *testing.T) {
	resetUIScale(t)
	setEffectiveUIScale(1)

	e := newImageEditor(image.NewRGBA(image.Rect(0, 0, 200, 100)))
	d := imageDisplay{
		size:  image.Pt(200, 100),
		frame: core.Bounds{Origin: core.Point{X: 20, Y: 40}, Size: core.Size{Width: 400, Height: 200}},
	}
	e.selectTool(editorToolCrop)
	box, ok := e.activeTransformBox(d)
	if !ok || !box.caps.resizeCorners || !box.caps.resizeEdges || box.caps.rotate {
		t.Fatalf("crop box caps = %+v (ok=%v), want corners+edges without rotate", box.caps, ok)
	}

	// Point where a rotate handle would live must not hit rotate for crop.
	aboveTopCenter := core.Point{X: 220, Y: 40 - transformRotateStem(1)}
	if h := box.hitTest(aboveTopCenter, 1, false); h == handleRotate {
		t.Fatalf("crop box exposed rotate handle")
	}

	// Drag NW corner from (0,0) -> (25,20).
	e.pan(core.GestureBegan, core.Point{X: 20, Y: 40}, d)
	e.pan(core.GestureEnded, core.Point{X: 70, Y: 80}, d)
	if e.crop != image.Rect(25, 20, 200, 100) {
		t.Fatalf("after NW drag crop = %v, want (25,20)-(200,100)", e.crop)
	}

	// Drag E edge from x=200 (stage 420) -> x=150 (stage 320).
	e.pan(core.GestureBegan, core.Point{X: 420, Y: 160}, d)
	e.pan(core.GestureEnded, core.Point{X: 320, Y: 160}, d)
	if e.crop != image.Rect(25, 20, 150, 100) {
		t.Fatalf("after E edge drag crop = %v, want (25,20)-(150,100)", e.crop)
	}

	// Drag S edge past N edge clamps at transformCropMinPx instead of inverting.
	e.pan(core.GestureBegan, core.Point{X: 195, Y: 240}, d)
	e.pan(core.GestureEnded, core.Point{X: 195, Y: 50}, d)
	if e.crop != image.Rect(25, 20, 150, 20+transformCropMinPx) {
		t.Fatalf("after inverted S edge drag crop = %v, want min height %d", e.crop, transformCropMinPx)
	}

	// Restore height via S edge, then move interior clamped to bounds.
	e.pan(core.GestureBegan, core.Point{X: 195, Y: 80 + core.Points(transformCropMinPx)*2}, d)
	e.pan(core.GestureEnded, core.Point{X: 195, Y: 180}, d)
	if e.crop != image.Rect(25, 20, 150, 70) {
		t.Fatalf("restored crop = %v, want (25,20)-(150,70)", e.crop)
	}
	// Interior center is image (87.5, 45) -> stage (195, 130). Drag far right/down.
	e.pan(core.GestureBegan, core.Point{X: 195, Y: 130}, d)
	e.pan(core.GestureEnded, core.Point{X: 500, Y: 400}, d)
	if e.crop != image.Rect(75, 50, 200, 100) {
		t.Fatalf("clamped move crop = %v, want (75,50)-(200,100)", e.crop)
	}

	// Cancelled drag restores pre-drag crop rectangle.
	e.pan(core.GestureBegan, core.Point{X: 170, Y: 140}, d)
	e.pan(core.GestureChanged, core.Point{X: 250, Y: 180}, d)
	e.pan(core.GestureCancelled, core.Point{}, d)
	if e.crop != image.Rect(75, 50, 200, 100) {
		t.Fatalf("cancelled crop drag changed crop to %v", e.crop)
	}

	// Starting a new crop drag outside the existing box keeps the existing box
	// until the pointer actually moves past the minimum size (no empty-crop flash),
	// and a tiny click restores the existing crop box.
	e.pan(core.GestureBegan, core.Point{X: 40, Y: 60}, d)
	if e.crop != image.Rect(75, 50, 200, 100) {
		t.Fatalf("GestureBegan outside existing crop cleared crop to %v", e.crop)
	}
	e.pan(core.GestureEnded, core.Point{X: 42, Y: 62}, d)
	if e.crop != image.Rect(75, 50, 200, 100) {
		t.Fatalf("tiny click outside existing crop changed crop to %v", e.crop)
	}
	e.pan(core.GestureBegan, core.Point{X: 40, Y: 60}, d)
	e.pan(core.GestureChanged, core.Point{X: 120, Y: 120}, d)
	e.pan(core.GestureEnded, core.Point{X: 120, Y: 120}, d)
	if e.crop != image.Rect(10, 10, 50, 40) {
		t.Fatalf("new outside crop drag = %v, want (10,10)-(50,40)", e.crop)
	}
}

func TestTransformBoxLayerResizeRotateAndBounds(t *testing.T) {
	resetUIScale(t)
	setEffectiveUIScale(1)

	canvas := image.NewRGBA(image.Rect(0, 0, 200, 200))
	e := newImageEditor(canvas)
	d := imageDisplay{
		size:  image.Pt(200, 200),
		frame: core.Bounds{Origin: core.Point{X: 50, Y: 50}, Size: core.Size{Width: 400, Height: 400}},
	}
	// Sticker layer: 40x40 centered at (100,100) -> stage center (250,250), size 80x80 (half 40x40).
	sticker := editorLayer{pixels: image.NewRGBA(image.Rect(0, 0, 40, 40)), scale: 1}
	e.putLayer(-1, sticker)

	box, ok := e.activeTransformBox(d)
	if !ok || !box.caps.resizeCorners || box.caps.resizeEdges || !box.caps.rotate {
		t.Fatalf("sticker box caps = %+v (ok=%v), want corners+rotate without edges", box.caps, ok)
	}

	// Edge midpoint on a sticker must NOT hit a side resize handle (no aspect distortion).
	if h := box.hitTest(core.Point{X: 290, Y: 250}, 1, false); h != handleMove {
		t.Fatalf("sticker edge hit = %v, want handleMove", h)
	}

	// Drag SE corner (290,290) outward to double distance -> (330,330), scale 1 -> 2.
	e.pan(core.GestureBegan, core.Point{X: 290, Y: 290}, d)
	e.pan(core.GestureChanged, core.Point{X: 330, Y: 330}, d)
	e.pan(core.GestureEnded, core.Point{X: 330, Y: 330}, d)
	if math.Abs(e.layers[0].scale-2.0) > 0.02 || len(e.history) != 2 {
		t.Fatalf("after SE drag scale=%.3f history=%d, want scale~2.0 history=2", e.layers[0].scale, len(e.history))
	}

	// Dragging corner extremely far clamps sticker scale (no unbounded size change).
	box, _ = e.activeTransformBox(d)
	se := core.Point{X: box.center.X + box.width/2, Y: box.center.Y + box.height/2}
	e.pan(core.GestureBegan, se, d)
	e.pan(core.GestureEnded, core.Point{X: 5000, Y: 5000}, d)
	maxAllowed := 1.5 * 200.0 / 40.0
	if math.Abs(e.layers[0].scale-maxAllowed) > 0.01 {
		t.Fatalf("clamped sticker max scale = %.3f, want %.3f", e.layers[0].scale, maxAllowed)
	}

	// Undo brings scale back to 2.0.
	e.undo()
	if math.Abs(e.layers[0].scale-2.0) > 0.02 {
		t.Fatalf("undo scale = %.3f, want 2.0", e.layers[0].scale)
	}

	// Drag rotate handle from top-center (0, -hh - stem) to right-center -> ~+90° (snaps to pi/2).
	box, _ = e.activeTransformBox(d)
	rotHandle := core.Point{X: box.center.X, Y: box.center.Y - box.height/2 - transformRotateStem(1)}
	if h := box.hitTest(rotHandle, 1, false); h != handleRotate {
		t.Fatalf("rotate handle hit = %v, want handleRotate", h)
	}
	e.pan(core.GestureBegan, rotHandle, d)
	e.pan(core.GestureChanged, core.Point{X: box.center.X + 120, Y: box.center.Y}, d)
	e.pan(core.GestureEnded, core.Point{X: box.center.X + 120, Y: box.center.Y}, d)
	if math.Abs(e.layers[0].angle-math.Pi/2) > 1e-6 {
		t.Fatalf("rotated angle = %.4f, want pi/2", e.layers[0].angle)
	}

	// Cancelling a rotation restores the previous angle and history length.
	histBefore := len(e.history)
	box, _ = e.activeTransformBox(d)
	// After 90° CW rotation, local top (0, -hh-stem) is at (+hh+stem, 0) in stage coords.
	rotHandle90 := core.Point{X: box.center.X + box.height/2 + transformRotateStem(1), Y: box.center.Y}
	e.pan(core.GestureBegan, rotHandle90, d)
	e.pan(core.GestureChanged, core.Point{X: box.center.X, Y: box.center.Y + 120}, d)
	e.pan(core.GestureCancelled, core.Point{}, d)
	if math.Abs(e.layers[0].angle-math.Pi/2) > 1e-6 || len(e.history) != histBefore {
		t.Fatalf("cancelled rotate left angle=%.4f history=%d (want pi/2, %d)", e.layers[0].angle, len(e.history), histBefore)
	}
}

func TestTransformHandleCursorsFollowRotation(t *testing.T) {
	if got := handleRotate.cursor(0, false); got != core.CursorGrab {
		t.Fatalf("idle rotate cursor = %v, want CursorGrab", got)
	}
	if got := handleRotate.cursor(0, true); got != core.CursorGrabbing {
		t.Fatalf("dragging rotate cursor = %v, want CursorGrabbing", got)
	}
	if got := handleE.cursor(0, false); got != core.CursorColResize {
		t.Fatalf("0° E cursor = %v, want CursorColResize", got)
	}
	if got := handleE.cursor(math.Pi/4, false); got != core.CursorNwseResize {
		t.Fatalf("45° E cursor = %v, want CursorNwseResize", got)
	}
	if got := handleE.cursor(math.Pi/2, false); got != core.CursorRowResize {
		t.Fatalf("90° E cursor = %v, want CursorRowResize", got)
	}
	if got := handleE.cursor(3*math.Pi/4, false); got != core.CursorNeswResize {
		t.Fatalf("135° E cursor = %v, want CursorNeswResize", got)
	}
}

func TestTransformBoxRotateHandleRecoversPressOriginAfterMouseDragThreshold(t *testing.T) {
	resetUIScale(t)
	setEffectiveUIScale(1)

	var v *lightboxViewport
	var disp *core.Memo[imageDisplay]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v = newLightboxViewport(cx, core.NewSignal(cx, false))
		v.stageSize = core.Size{Width: 500, Height: 500}
		v.startEdit(image.NewRGBA(image.Rect(0, 0, 200, 200)))
		e := v.editor.GetUntracked()
		e.putLayer(-1, editorLayer{pixels: image.NewRGBA(image.Rect(0, 0, 40, 40)), scale: 1})
		v.editor.Set(e)
		disp = core.NewMemo(cx, func() imageDisplay {
			return imageDisplay{
				size:  image.Pt(200, 200),
				frame: core.Bounds{Origin: core.Point{X: 50, Y: 50}, Size: core.Size{Width: 400, Height: 400}},
			}
		})
		return core.View{Style: fillBox}
	}, nsgotest.Size(500, 500))
	app.Advance(0)

	box, ok := v.editor.GetUntracked().activeTransformBox(disp.Get())
	if !ok {
		t.Fatal("missing transform box")
	}
	// Press down directly on the rotate knob, but GestureBegan fires only after
	// moving 24pt horizontally past the mouse drag threshold (outside hitRadius).
	knob := core.Point{X: box.center.X, Y: box.center.Y - box.height/2 - transformRotateStem(1)}
	drag := core.Point{X: 24, Y: 0}
	beganAt := core.Point{X: knob.X + drag.X, Y: knob.Y + drag.Y}
	app.Post(func() {
		v.onPan(core.PanEvent{
			Phase:       core.GestureBegan,
			Pointer:     core.PointerMouse,
			Position:    beganAt,
			Translation: drag,
		}, disp)
		v.onPan(core.PanEvent{
			Phase:       core.GestureEnded,
			Pointer:     core.PointerMouse,
			Position:    core.Point{X: box.center.X + 120, Y: box.center.Y},
			Translation: core.Point{X: box.center.X + 120 - knob.X, Y: box.center.Y - knob.Y},
		}, disp)
	})
	app.Advance(0)

	got := v.editor.GetUntracked()
	if got.selected != 0 {
		t.Fatalf("layer deselected on brisk mouse rotate drag: selected = %d", got.selected)
	}
	if math.Abs(got.layers[0].angle-math.Pi/2) > 1e-6 {
		t.Fatalf("rotated angle = %.4f, want pi/2", got.layers[0].angle)
	}
}

func TestImageEditorContextMenu(t *testing.T) {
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
