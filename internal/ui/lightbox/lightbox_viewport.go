// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const (
	lightboxEditorPad = core.Points(12)
	ZoomStep          = 1.35
)

type Zone uint8

const (
	lightboxHidden Zone = iota
	lightboxAll
	Left
	Right
	Top
)

const (
	HintDuration = 1500 * time.Millisecond
	LeaveDelay   = 250 * time.Millisecond
)

type Chrome struct {
	cx       *core.Scope
	zone     *core.Signal[Zone]
	hide     *kit.ScopeTimer
	navigate func(forward bool)
}

func NewChrome(cx *core.Scope, navigate func(bool)) *Chrome {
	return &Chrome{cx: cx, zone: core.NewSignal(cx, lightboxAll), hide: kit.NewScopeTimer(cx), navigate: navigate}
}

func (c *Chrome) Visible(zone Zone) bool {
	shown := c.zone.Get()
	return shown == lightboxAll || shown == zone
}

func (c *Chrome) show(zone Zone) {
	c.hide.Cancel()
	c.zone.Set(zone)
}

func (c *Chrome) clear() { c.show(lightboxHidden) }

func (c *Chrome) leave() {
	if c.zone.GetUntracked() != lightboxHidden && !c.hide.Active() {
		c.hide.After(LeaveDelay, c.clear)
	}
}

func (c *Chrome) Stage(cx *core.Scope, box core.LayoutBox, fullscreen func() bool, children ...core.Node) core.Node {
	core.Watch(cx, fullscreen, func(bool) {
		c.show(lightboxAll)
		c.hide.After(HintDuration, c.clear)
	})
	return core.View{
		TestID: "lightbox-stage",
		Style:  kit.FillBox,
		OnMouseMove: func(ev core.MouseEvent) {
			if ev.PressedButton != core.MouseButtonNone {
				return
			}
			width := box.Width()
			edge := min(kit.Pt(cx, 72), width/4)
			switch {
			case fullscreen() && ev.Position.Y < kit.Pt(cx, 56):
				c.show(Top)
			case ev.Position.X < edge:
				c.show(Left)
			case ev.Position.X > width-edge:
				c.show(Right)
			default:
				c.leave()
			}
		},
		OnMouseLeave: func(core.MouseEvent) { c.leave() },
		Children:     children,
	}
}

func (c *Chrome) OnTap(cx *core.Scope, ev core.PressEvent) {
	if ev.Clicks != 1 || ev.Carried || (ev.Pointer != core.PointerTouch && !kit.TouchInput(cx)) {
		return
	}
	if c.zone.GetUntracked() == lightboxHidden {
		c.show(lightboxAll)
	} else {
		c.clear()
	}
}

func (c *Chrome) OnPan(ev core.PanEvent) {
	if ev.Phase != core.GestureEnded || ev.Pointer != core.PointerTouch {
		return
	}
	dx, dy := float64(ev.Translation.X), float64(ev.Translation.Y)
	if math.Abs(dx) >= float64(kit.Pt(c.cx, kit.DefaultSwipeThreshold)) && math.Abs(dx) >= math.Abs(dy)*float64(kit.DefaultSwipeMinHorizRatio) {
		c.navigate(dx < 0)
	}
}

// The editor, its selection and the picture share one stage transform.
type Viewport struct {
	cx         *core.Scope
	Stage      core.Ref
	fullscreen *core.Signal[bool]
	Editor     *core.Signal[Editor]
	Editing    *core.Memo[bool]
	cursor     *core.Memo[core.Cursor]

	stageSize, displaySize        core.Size
	lastDisplay                   imageDisplay
	lastTouchPoint                core.Point
	Scale                         *core.Signal[float32]
	pan                           core.Point
	panning                       *core.Signal[bool]
	hoverHandle                   *core.Signal[transformHandle]
	hoverAngle                    *core.Signal[float64]
	contextOnLayer                *core.Signal[bool]
	panStart, pinchStart          core.Point
	pinchScale                    float32
	animScale, animPanX, animPanY *core.AnimatedValue
}

func NewViewport(cx *core.Scope, fullscreen *core.Signal[bool]) *Viewport {
	v := &Viewport{
		cx:             cx,
		fullscreen:     fullscreen,
		Editor:         core.NewSignalFunc(cx, Editor{brush: 1, Version: 100}, nil),
		Scale:          core.NewSignal[float32](cx, 1),
		panning:        core.NewSignal(cx, false),
		hoverHandle:    core.NewSignal(cx, handleNone),
		hoverAngle:     core.NewSignal[float64](cx, 0),
		contextOnLayer: core.NewSignal(cx, false),
		pinchScale:     1,
		animScale:      core.NewAnimatedValue(cx, 1),
		animPanX:       core.NewAnimatedValue(cx, 0),
		animPanY:       core.NewAnimatedValue(cx, 0),
	}
	v.Editing = core.NewMemo(cx, func() bool { return v.Editor.Get().Pixels != nil })
	v.cursor = core.NewMemo(cx, func() core.Cursor {
		if v.Editing.Get() {
			e := v.Editor.Get()
			if e.cropDrag != nil {
				if e.cropDrag.handle == handleNone {
					return core.CursorCrosshair
				}
				return e.cropDrag.handle.cursor(0, true)
			}
			if e.drag != nil {
				var angle float64
				if e.selected >= 0 && e.selected < len(e.Layers) {
					angle = e.Layers[e.selected].angle
				}
				return e.drag.handle.cursor(angle, true)
			}
			if h := v.hoverHandle.Get(); h != handleNone {
				return h.cursor(v.hoverAngle.Get(), false)
			}
			if e.Cropping() {
				return core.CursorCrosshair
			}
			return core.CursorAuto
		}
		return lightboxStageCursor(false, v.Scale.Get(), v.panning.Get())
	})
	return v
}

func (v *Viewport) StartEdit(original *image.RGBA) {
	v.ResetZoom(false)
	v.hoverHandle.Set(handleNone)
	v.contextOnLayer.Set(false)
	previous := v.Editor.GetUntracked()
	e := NewEditor(original)
	e.color, e.brush, e.Version = previous.color, previous.brush, previous.Version+1
	v.Editor.Set(e)
}

func (v *Viewport) ResetEditor() {
	v.hoverHandle.Set(handleNone)
	v.contextOnLayer.Set(false)
	e := v.Editor.GetUntracked()
	v.Editor.Set(Editor{color: e.color, brush: e.brush, Version: e.Version})
}

func (v *Viewport) applyEdit(change func(*Editor)) {
	e := v.Editor.GetUntracked()
	if e.Pixels == nil {
		return
	}
	change(&e)
	v.Editor.Set(e)
}

func (v *Viewport) prepareContextMenu(pos core.Point, disp imageDisplay, keyboard bool) {
	e := v.Editor.GetUntracked()
	if e.Pixels == nil || e.Cropping() {
		v.contextOnLayer.Set(false)
		return
	}
	if keyboard {
		v.contextOnLayer.Set(e.selected >= 0 && e.selected < len(e.Layers))
		return
	}
	unzoomed := v.unzoom(pos)
	hit := -1
	if e.selected >= 0 && e.selected < len(e.Layers) {
		if box, ok := e.activeTransformBox(disp); ok && box.hitTest(unzoomed, v.transformScaleFactor(), kit.TouchInput(v.cx)) != handleNone {
			hit = e.selected
		}
	}
	if hit < 0 && disp.frame.Size.Width > 0 && disp.frame.Size.Height > 0 {
		imgX, imgY := disp.stageToImage(unzoomed)
		hit = e.layerAt(imgX, imgY)
	}
	if hit >= 0 {
		if e.tool != editorToolLayer || e.selected != hit {
			e.selectTool(editorToolLayer)
			e.selected = hit
			v.Editor.Set(e)
		}
		v.contextOnLayer.Set(true)
		return
	}
	if e.selected >= 0 {
		e.selected = -1
		v.Editor.Set(e)
	}
	v.contextOnLayer.Set(false)
}

func (v *Viewport) PrepareTouchContextMenu() {
	v.prepareContextMenu(v.lastTouchPoint, v.lastDisplay, false)
}

func (v *Viewport) CancelCrop() {
	e := v.Editor.GetUntracked()
	if !e.Cropping() {
		return
	}
	e.cancelCrop()
	v.Editor.Set(e)
}

func (v *Viewport) ConfirmCrop() {
	e := v.Editor.GetUntracked()
	if !e.Cropping() {
		return
	}
	e.confirmCrop()
	v.Editor.Set(e)
}

func (v *Viewport) CanShrink() bool {
	return !v.Editing.GetUntracked() && !v.fullscreen.GetUntracked() && v.Scale.GetUntracked() <= 1.001 && v.pan == (core.Point{})
}

func (v *Viewport) Zoomed() bool {
	return v.Scale.Get() > 1.05
}

func (v *Viewport) ZoomLabel() string {
	pct := int(math.Round(float64(v.Scale.Get()) * 100))
	return fmt.Sprintf("%d%%", max(100, pct))
}

func (v *Viewport) ResetZoom(animated bool) {
	v.applyTransform(1, core.Point{}, animated)
}

func (v *Viewport) clampPan(scale float32, pan core.Point) core.Point {
	if scale <= 1 {
		return core.Point{}
	}
	maxX := max(0, (v.displaySize.Width*core.Points(scale)-v.stageSize.Width)/2)
	maxY := max(0, (v.displaySize.Height*core.Points(scale)-v.stageSize.Height)/2)
	return core.Point{X: min(max(pan.X, -maxX), maxX), Y: min(max(pan.Y, -maxY), maxY)}
}

func (v *Viewport) applyTransform(scale float32, pan core.Point, animated bool) {
	v.Scale.Set(scale)
	v.pan = pan
	if animated && !v.Editing.GetUntracked() && !core.Untracked(v.cx, v.cx.Env().ReduceMotion) {
		cfg := kit.MotionZoomSpring()
		v.cx.StartAnimation(core.Parallel(
			core.Spring(v.animScale, float64(scale), cfg),
			core.Spring(v.animPanX, float64(pan.X), cfg),
			core.Spring(v.animPanY, float64(pan.Y), cfg),
		), nil)
	} else {
		v.animScale.Set(float64(scale))
		v.animPanX.Set(float64(pan.X))
		v.animPanY.Set(float64(pan.Y))
	}
}

func (v *Viewport) zoomAround(fromScale float32, from core.Point, scale float32, anchor core.Point, animated bool) {
	scale = min(max(scale, 1), 8)
	if fromScale <= 0 {
		fromScale = 1
	}
	dx := anchor.X - v.stageSize.Width/2
	dy := anchor.Y - v.stageSize.Height/2
	ratio := core.Points(scale / fromScale)
	pan := core.Point{X: dx - (dx-from.X)*ratio, Y: dy - (dy-from.Y)*ratio}
	v.applyTransform(scale, v.clampPan(scale, pan), animated)
}

func (v *Viewport) ZoomCentered(scale float32) {
	center := core.Point{X: v.stageSize.Width / 2, Y: v.stageSize.Height / 2}
	v.zoomAround(v.Scale.Get(), v.pan, scale, center, true)
}

func (v *Viewport) onPress(ev core.PressEvent, chrome *Chrome, display *core.Memo[imageDisplay], editText func(int)) {
	if e := v.Editor.GetUntracked(); e.Pixels != nil {
		if ev.Carried || ev.Clicks > 1 || len(e.Layers) == 0 || e.tool == editorToolCrop {
			return
		}
		d := display.Get()
		unzoomed := v.unzoom(ev.Position)
		if e.selected >= 0 {
			if box, ok := e.activeTransformBox(d); ok {
				if h := box.hitTest(unzoomed, v.transformScaleFactor(), ev.Pointer == core.PointerTouch || kit.TouchInput(v.cx)); h == handleRotate || h.isCorner() {
					return
				}
			}
		}
		imgX, imgY := d.stageToImage(unzoomed)
		index := e.layerAt(imgX, imgY)
		if index >= 0 || e.tool == editorToolLayer {
			e.selectTool(editorToolLayer)
			e.selected = index
			v.Editor.Set(e)
		}
		if index >= 0 && e.Layers[index].text != "" {
			editText(index)
		}
		return
	}
	if ev.Clicks != 2 {
		chrome.OnTap(v.cx, ev)
		return
	}
	chrome.clear()
	if v.Zoomed() {
		v.ResetZoom(true)
	} else {
		v.zoomAround(v.Scale.Get(), v.pan, 2.5, ev.Position, true)
	}
}

func (v *Viewport) panTo(x, y core.Points) {
	if scale := v.Scale.Get(); scale > 1 {
		v.applyTransform(scale, v.clampPan(scale, core.Point{X: x, Y: y}), false)
	}
}

func (v *Viewport) unzoom(point core.Point) core.Point {
	x, y := unzoomStagePoint(float32(point.X), float32(point.Y), float32(v.stageSize.Width), float32(v.stageSize.Height), v.Scale.GetUntracked(), float32(v.pan.X), float32(v.pan.Y))
	return core.Point{X: core.Points(x), Y: core.Points(y)}
}

func (v *Viewport) onPan(ev core.PanEvent, display *core.Memo[imageDisplay]) {
	if e := v.Editor.GetUntracked(); e.Pixels != nil {
		point := ev.Position
		if frame, ok := v.Stage.Bounds(); ok && frame.Size.Width > 0 && frame.Size.Height > 0 {
			point.X = ev.PagePosition.X - frame.Origin.X
			point.Y = ev.PagePosition.Y - frame.Origin.Y
		}
		handleScale := v.transformScaleFactor()
		touch := ev.Pointer == core.PointerTouch || kit.TouchInput(v.cx)
		disp := display.Get()
		if ev.Phase == core.GestureBegan && ev.Translation != (core.Point{}) {
			// Native pan gestures fire GestureBegan only after the drag threshold
			// is crossed, so hit-test handles at the actual press-down origin
			// before advancing to the current pointer position.
			start := core.Point{X: point.X - ev.Translation.X, Y: point.Y - ev.Translation.Y}
			e.panWith(core.GestureBegan, v.unzoom(start), disp, handleScale, touch)
			e.panWith(core.GestureChanged, v.unzoom(point), disp, handleScale, touch)
		} else {
			e.panWith(ev.Phase, v.unzoom(point), disp, handleScale, touch)
		}
		v.Editor.Set(e)
		return
	}
	switch ev.Phase {
	case core.GestureBegan:
		v.panStart = v.pan
		v.panning.Set(v.Scale.Get() > 1)
	case core.GestureChanged, core.GestureEnded:
		v.panTo(v.panStart.X+ev.Translation.X, v.panStart.Y+ev.Translation.Y)
		if ev.Phase == core.GestureEnded {
			v.panning.Set(false)
		}
	case core.GestureCancelled:
		v.panning.Set(false)
	}
}

func (v *Viewport) onPinch(ev core.GestureEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		v.pinchScale, v.pinchStart = v.Scale.Get(), v.pan
	case core.GestureChanged, core.GestureEnded:
		if ev.Value > 0 {
			v.zoomAround(v.pinchScale, v.pinchStart, v.pinchScale*ev.Value, ev.Position, false)
		}
	}
}

func (v *Viewport) onWheel(ev core.WheelEvent) bool {
	if ev.Modifiers.Control || !ev.Touchpad {
		factor := float32(math.Exp(float64(ev.Delta.Y) * 0.004))
		scale := v.Scale.Get()
		v.zoomAround(scale, v.pan, scale*factor, ev.Position, false)
	} else {
		v.panTo(v.pan.X+ev.Delta.X, v.pan.Y+ev.Delta.Y)
	}
	return true
}

func (v *Viewport) Layout(cx *core.Scope, size func() core.Size, source func() core.ImageSource) *core.Memo[imageDisplay] {
	display := core.NewMemo(cx, func() imageDisplay {
		pixels := source().Pixels
		if pixels == nil {
			return imageDisplay{}
		}
		return lightboxDisplay(kit.Scale(cx), size(), pixels.Bounds().Size(), v.Editing.Get())
	})
	// Re-clamp when a crop or rotation changes the fitted frame, too.
	cx.Effect(func() {
		sz := size()
		if sz.Width <= 0 || sz.Height <= 0 {
			return
		}
		v.stageSize = sz
		d := display.Get()
		v.lastDisplay = d
		v.displaySize = d.frame.Size
		if v.displaySize.Width <= 0 || v.displaySize.Height <= 0 {
			v.displaySize = sz
		}
		if scale := v.Scale.GetUntracked(); scale > 1 {
			if pan := v.clampPan(scale, v.pan); pan != v.pan {
				v.applyTransform(scale, pan, false)
			}
		}
	})
	return display
}

func (v *Viewport) View(chrome *Chrome, editText func(int), display *core.Memo[imageDisplay], stageOpacity func() (core.Opacity, core.AnimatedNode), children ...core.Node) core.Node {
	return core.View{
		Ref:     &v.Stage,
		TestID:  "image-editor-viewport",
		OnPress: func(ev core.PressEvent) { v.onPress(ev, chrome, display, editText) },
		OnPan: func(ev core.PanEvent) {
			if ev.Phase == core.GestureBegan {
				chrome.clear()
			}
			if !v.Editing.GetUntracked() && v.Scale.GetUntracked() == 1 {
				chrome.OnPan(ev)
				return
			}
			v.onPan(ev, display)
		},
		OnPinch: func(ev core.GestureEvent) {
			if ev.Phase == core.GestureBegan {
				chrome.clear()
			}
			v.onPinch(ev)
		},
		OnWheel:      v.onWheel,
		TouchPassive: true,
		OnTouch: func(ev core.TouchEvent) {
			if ev.Phase == core.TouchStart && len(ev.Touches) == 1 {
				pt := ev.Touches[0].Position
				if frame, ok := v.Stage.Bounds(); ok && frame.Size.Width > 0 && frame.Size.Height > 0 {
					pt.X = ev.Touches[0].PagePosition.X - frame.Origin.X
					pt.Y = ev.Touches[0].PagePosition.Y - frame.Origin.Y
				}
				v.lastTouchPoint = pt
			}
		},
		OnContextMenu: func(ev core.ContextMenuEvent) {
			if v.Editing.GetUntracked() {
				pt := ev.Position
				if !ev.Keyboard {
					if frame, ok := v.Stage.Bounds(); ok && frame.Size.Width > 0 && frame.Size.Height > 0 {
						pt.X = ev.PagePosition.X - frame.Origin.X
						pt.Y = ev.PagePosition.Y - frame.Origin.Y
					}
				}
				v.prepareContextMenu(pt, display.Get(), ev.Keyboard)
			}
			ev.Decline()
		},
		OnMouseMove: func(ev core.MouseEvent) {
			if ev.PressedButton != core.MouseButtonNone || !v.Editing.GetUntracked() {
				return
			}
			e := v.Editor.GetUntracked()
			if box, ok := e.activeTransformBox(display.Get()); ok {
				h := box.hitTest(v.unzoom(ev.Position), v.transformScaleFactor(), false)
				if h == handleMove && e.Cropping() && e.Crop == e.Pixels.Bounds() {
					h = handleNone
				}
				v.hoverHandle.Set(h)
				v.hoverAngle.Set(box.angle)
			} else {
				v.hoverHandle.Set(handleNone)
			}
		},
		OnMouseLeave: func(core.MouseEvent) { v.hoverHandle.Set(handleNone) },
		StyleFunc: func() core.Style {
			return core.Style{
				Width:          core.Pct(100),
				Height:         core.Pct(100),
				Position:       core.Relative,
				Overflow:       core.Hidden,
				Background:     theme.ColorRail,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         v.cursor.Get(),
			}
		},
		Children: []core.Node{core.View{
			StyleFunc: func() core.Style {
				opacity, fade := stageOpacity()
				return core.Style{
					Opacity:        opacity,
					Width:          core.Pct(100),
					Height:         core.Pct(100),
					Position:       core.Relative,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Animated: &core.AnimatedStyle{
						Opacity:    fade,
						TranslateX: v.animPanX,
						TranslateY: v.animPanY,
						Scale:      v.animScale,
					},
				}
			},
			Children: append(children, v.layerOverlay(display), v.transformOverlay(display)),
		}},
	}
}

func (d imageDisplay) PictureStyle() core.Style {
	if d.frame.Size.Width > 0 && d.frame.Size.Height > 0 {
		return lightboxFrameStyle(d.frame)
	}
	return core.Style{Width: core.Pct(100), Height: core.Pct(100)}
}

func lightboxFrameStyle(frame core.Bounds) core.Style {
	return core.Style{
		Position: core.Absolute,
		Left:     core.Pt(frame.Origin.X),
		Top:      core.Pt(frame.Origin.Y),
		Width:    core.Pt(frame.Size.Width),
		Height:   core.Pt(frame.Size.Height),
	}
}

// lightboxStageCursor is the pointer over the image stage: an open hand while
// a zoomed image can be dragged, a closed hand while it is being dragged.
func lightboxStageCursor(editing bool, scale float32, panning bool) core.Cursor {
	switch {
	case editing:
		return core.CursorAuto
	case panning:
		return core.CursorGrabbing
	case scale > 1.0:
		return core.CursorGrab
	default:
		return core.CursorAuto
	}
}

// ContainBounds fits a w by h picture inside box, centered.
func ContainBounds(w, h int, box core.Bounds) core.Bounds {
	if w <= 0 || h <= 0 || box.Size.Width <= 0 || box.Size.Height <= 0 {
		return core.Bounds{}
	}
	scale := min(box.Size.Width/core.Points(w), box.Size.Height/core.Points(h))
	size := core.Size{Width: core.Points(w) * scale, Height: core.Points(h) * scale}
	return core.Bounds{
		Origin: core.Point{
			X: box.Origin.X + (box.Size.Width-size.Width)/2,
			Y: box.Origin.Y + (box.Size.Height-size.Height)/2,
		},
		Size: size,
	}
}

func InsetBounds(b core.Bounds, d core.Points) core.Bounds {
	b.Origin.X += d
	b.Origin.Y += d
	b.Size.Width -= 2 * d
	b.Size.Height -= 2 * d
	return b
}
