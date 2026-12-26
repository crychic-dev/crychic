// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"
)

type lightboxEditorConfig struct {
	stageSize   func() core.Size
	stageBounds func() (core.Bounds, bool)
	transform   func() (scale float32, panX, panY core.Points)
}

// lightboxEditor owns the viewer's image editing mode: the working picture,
// tool settings, undo history, crop selection and editing gestures.
type lightboxEditor struct {
	a   *App
	cfg lightboxEditorConfig

	editing       *core.Signal[bool]
	activeTool    *core.Signal[editorTool]
	colorIdx      *core.Signal[int]
	brushIdx      *core.Signal[int]
	editVer       *core.Signal[uint64]
	undoCount     *core.Signal[int]
	cropActive    *core.Signal[bool]
	cropRectStage *core.Signal[core.Bounds]

	editImg     *image.RGBA
	undoStack   []*image.RGBA
	strokeSrc   *image.RGBA
	mosaicCache map[image.Point]color.RGBA
	drawPrevX   int
	drawPrevY   int
	drawHasPrev bool
	cropAnchor  core.Point
}

func newLightboxEditor(cx *core.Scope, a *App, cfg lightboxEditorConfig) *lightboxEditor {
	return &lightboxEditor{
		a:             a,
		cfg:           cfg,
		editing:       core.NewSignal(cx, false),
		activeTool:    core.NewSignal(cx, editorToolDraw),
		colorIdx:      core.NewSignal(cx, 0),
		brushIdx:      core.NewSignal(cx, 1),
		editVer:       core.NewSignal[uint64](cx, 100),
		undoCount:     core.NewSignal(cx, 0),
		cropActive:    core.NewSignal(cx, false),
		cropRectStage: core.NewSignal(cx, core.Bounds{}),
	}
}

func (e *lightboxEditor) active() bool {
	return e.editing.Get() && e.editImg != nil
}

func (e *lightboxEditor) reset() {
	e.editing.Set(false)
	e.activeTool.Set(editorToolDraw)
	e.cropActive.Set(false)
	e.cropRectStage.Set(core.Bounds{})
	e.editImg = nil
	e.undoStack = nil
	e.strokeSrc = nil
	e.mosaicCache = nil
	e.undoCount.Set(0)
	e.drawHasPrev = false
}

func (e *lightboxEditor) begin(px *image.RGBA) {
	e.editImg = cloneRGBA(px)
	e.undoStack = nil
	e.undoCount.Set(0)
	e.cropActive.Set(false)
	e.cropRectStage.Set(core.Bounds{})
	e.activeTool.Set(editorToolDraw)
	e.editing.Set(true)
	e.editVer.Update(func(v uint64) uint64 { return v + 1 })
}

func (e *lightboxEditor) pixels() (*image.RGBA, uint64) {
	if e.editing.Get() && e.editImg != nil {
		return e.editImg, e.editVer.Get()
	}
	return nil, 0
}

func (e *lightboxEditor) image() *image.RGBA {
	return e.editImg
}

func (e *lightboxEditor) nextDataKey() string {
	e.editVer.Update(func(v uint64) uint64 { return v + 1 })
	return fmt.Sprintf("edited-%d", e.editVer.GetUntracked())
}

func (e *lightboxEditor) bumpVersion() {
	e.editVer.Update(func(v uint64) uint64 { return v + 1 })
}

func (e *lightboxEditor) pushUndo() {
	if e.editImg == nil {
		return
	}
	const maxUndo = 20
	if len(e.undoStack) >= maxUndo {
		e.undoStack = e.undoStack[1:]
	}
	e.undoStack = append(e.undoStack, cloneRGBA(e.editImg))
	e.undoCount.Set(len(e.undoStack))
}

func (e *lightboxEditor) undo() {
	if len(e.undoStack) == 0 {
		return
	}
	e.editImg = e.undoStack[len(e.undoStack)-1]
	e.undoStack = e.undoStack[:len(e.undoStack)-1]
	e.undoCount.Set(len(e.undoStack))
	e.cropActive.Set(false)
	e.cropRectStage.Set(core.Bounds{})
	e.bumpVersion()
}

func (e *lightboxEditor) rotate(cw bool) {
	if e.editImg == nil {
		return
	}
	e.pushUndo()
	if cw {
		e.editImg = rotateRGBA90CW(e.editImg)
	} else {
		e.editImg = rotateRGBA90CCW(e.editImg)
	}
	e.cropActive.Set(false)
	e.cropRectStage.Set(core.Bounds{})
	e.bumpVersion()
}

func (e *lightboxEditor) applyCrop() {
	if e.editImg == nil || !e.cropActive.Get() {
		return
	}
	cr := e.cropRectStage.Get()
	sz := e.cfg.stageSize()
	b := e.editImg.Bounds()
	rx, ry, rw, rh := fitImageRect(float32(sz.Width), float32(sz.Height), b.Dx(), b.Dy(), 12)
	if rw <= 0 || rh <= 0 {
		return
	}
	x0, y0 := stagePointToImagePixel(float32(cr.Origin.X), float32(cr.Origin.Y), rx, ry, rw, rh, b.Dx(), b.Dy())
	x1, y1 := stagePointToImagePixel(float32(cr.Origin.X+cr.Size.Width), float32(cr.Origin.Y+cr.Size.Height), rx, ry, rw, rh, b.Dx(), b.Dy())
	rect := image.Rect(x0, y0, x1, y1).Canon()
	if rect.Dx() < 4 || rect.Dy() < 4 {
		e.cropActive.Set(false)
		e.cropRectStage.Set(core.Bounds{})
		return
	}
	e.pushUndo()
	e.editImg = cropRGBA(e.editImg, rect)
	e.cropActive.Set(false)
	e.cropRectStage.Set(core.Bounds{})
	e.bumpVersion()
}

func (e *lightboxEditor) brushRadius(img *image.RGBA) int {
	if img == nil {
		return 4
	}
	edge := max(img.Bounds().Dx(), img.Bounds().Dy())
	scale := float64(edge) / 800.0
	if scale < 0.6 {
		scale = 0.6
	}
	baseR := []float64{3.0, 7.0, 14.0}[e.brushIdx.Get()]
	r := int(math.Round(baseR * scale))
	if r < 2 {
		r = 2
	}
	return r
}

func (e *lightboxEditor) onPan(ev core.PanEvent) {
	if e.editImg == nil {
		return
	}
	sz := e.cfg.stageSize()
	sx, sy := float32(ev.Position.X), float32(ev.Position.Y)
	if sb, ok := e.cfg.stageBounds(); ok && sb.Size.Width > 0 && sb.Size.Height > 0 {
		sz = sb.Size
		sx = float32(ev.PagePosition.X - sb.Origin.X)
		sy = float32(ev.PagePosition.Y - sb.Origin.Y)
	}
	scale, panX, panY := e.cfg.transform()
	// Invert current zoom/pan transform so drawing and cropping follow the
	// cursor accurately at any zoom level.
	ux, uy := unzoomStagePoint(
		sx, sy,
		float32(sz.Width), float32(sz.Height),
		scale, float32(panX), float32(panY),
	)
	b := e.editImg.Bounds()
	rx, ry, rw, rh := fitImageRect(float32(sz.Width), float32(sz.Height), b.Dx(), b.Dy(), 12)
	if rw <= 0 || rh <= 0 {
		return
	}
	switch e.activeTool.Get() {
	case editorToolDraw, editorToolBlur, editorToolMosaic:
		tool := e.activeTool.Get()
		px, py := stagePointToImagePixel(ux, uy, rx, ry, rw, rh, b.Dx(), b.Dy())
		col := editorColorSwatches[e.colorIdx.Get()].RGBA
		rad := e.brushRadius(e.editImg)
		applyStroke := func(x0, y0, x1, y1 int) {
			switch tool {
			case editorToolDraw:
				drawBrushSegment(e.editImg, x0, y0, x1, y1, col, rad)
			case editorToolBlur:
				effRad := max(6, rad*3)
				blurK := min(28, max(3, effRad/2))
				drawBlurSegment(e.editImg, e.strokeSrc, x0, y0, x1, y1, effRad, blurK)
			case editorToolMosaic:
				effRad := max(6, rad*3)
				blockSize := max(4, effRad/2)
				drawMosaicSegment(e.editImg, e.strokeSrc, x0, y0, x1, y1, effRad, blockSize, e.mosaicCache)
			}
		}
		switch ev.Phase {
		case core.GestureBegan:
			e.pushUndo()
			if len(e.undoStack) > 0 {
				e.strokeSrc = e.undoStack[len(e.undoStack)-1]
			}
			if tool == editorToolMosaic {
				e.mosaicCache = make(map[image.Point]color.RGBA)
			} else {
				e.mosaicCache = nil
			}
			applyStroke(px, py, px, py)
			e.drawPrevX, e.drawPrevY, e.drawHasPrev = px, py, true
			e.bumpVersion()
		case core.GestureChanged:
			if !e.drawHasPrev {
				e.drawPrevX, e.drawPrevY, e.drawHasPrev = px, py, true
			}
			applyStroke(e.drawPrevX, e.drawPrevY, px, py)
			e.drawPrevX, e.drawPrevY = px, py
			e.bumpVersion()
		case core.GestureEnded:
			if e.drawHasPrev {
				applyStroke(e.drawPrevX, e.drawPrevY, px, py)
				e.bumpVersion()
			}
			e.drawHasPrev = false
			e.strokeSrc = nil
			e.mosaicCache = nil
		}
	case editorToolCrop:
		clampPt := func(x, y float32) core.Point {
			if x < rx {
				x = rx
			} else if x > rx+rw {
				x = rx + rw
			}
			if y < ry {
				y = ry
			} else if y > ry+rh {
				y = ry + rh
			}
			return core.Point{X: core.Points(x), Y: core.Points(y)}
		}
		pt := clampPt(ux, uy)
		switch ev.Phase {
		case core.GestureBegan:
			e.cropAnchor = pt
			e.cropActive.Set(true)
			e.cropRectStage.Set(core.Bounds{Origin: pt})
		case core.GestureChanged, core.GestureEnded:
			x0, y0 := e.cropAnchor.X, e.cropAnchor.Y
			x1, y1 := pt.X, pt.Y
			if x1 < x0 {
				x0, x1 = x1, x0
			}
			if y1 < y0 {
				y0, y1 = y1, y0
			}
			e.cropRectStage.Set(core.Bounds{
				Origin: core.Point{X: x0, Y: y0},
				Size:   core.Size{Width: x1 - x0, Height: y1 - y0},
			})
		}
	}
}

func (e *lightboxEditor) toolbar(cx *core.Scope) core.Node {
	a := e.a
	toolBtn := func(icon func() *core.SVG, label func() string, active func() bool, onPress func()) core.Node {
		return core.View{
			LabelFunc: label,
			Tooltip:   a.tooltipFunc(label),
			OnPress:   func(core.PressEvent) { onPress() },
			StyleFunc: func() core.Style {
				p := a.roles()
				bg := core.Transparent
				if active != nil && active() {
					bg = p.Active
				}
				return core.Style{
					Height:       core.Pt(uiPt(30)),
					Padding:      edgesXY(uiPt(10), 0),
					CornerRadius: uiPt(7),
					Direction:    core.Row,
					AlignItems:   core.AlignCenter,
					Gap:          uiPt(6),
					Background:   bg,
					Cursor:       core.CursorPointer,
					Hover:        &core.Style{Background: p.Hover},
				}
			},
			Children: []core.Node{
				core.Icon{
					SVG: icon(),
					StyleFunc: func() core.Style {
						p := a.roles()
						c := p.TextSecondary
						if active != nil && active() {
							c = p.Text
						}
						return core.Style{FontSize: uiPt(14), Color: c}
					},
				},
				core.Text{
					ContentFunc: label,
					StyleFunc: func() core.Style {
						p := a.roles()
						c := p.TextSecondary
						if active != nil && active() {
							c = p.Text
						}
						return core.Style{FontSize: uiPt(12.5), FontWeight: core.FontWeightMedium, Color: c}
					},
				},
			},
		}
	}

	localizedColorName := func(raw string) string {
		switch raw {
		case "Red":
			return locales.EditorColorRed(cx)
		case "Yellow":
			return locales.EditorColorYellow(cx)
		case "Green":
			return locales.EditorColorGreen(cx)
		case "Blue":
			return locales.EditorColorBlue(cx)
		case "White":
			return locales.EditorColorWhite(cx)
		case "Black":
			return locales.EditorColorBlack(cx)
		default:
			return raw
		}
	}
	swatches := make([]core.Node, 0, len(editorColorSwatches))
	for i, sw := range editorColorSwatches {
		idx := i
		hex := sw.Hex
		name := sw.Name
		swatches = append(swatches, core.View{
			LabelFunc: func() string { return locales.ModalColorLabel(cx, localizedColorName(name)) },
			Tooltip:   a.tooltipFunc(func() string { return localizedColorName(name) }),
			OnPress: func(core.PressEvent) {
				e.activeTool.Set(editorToolDraw)
				e.colorIdx.Set(idx)
			},
			StyleFunc: func() core.Style {
				p := a.roles()
				bw := core.Points(1)
				bc := p.Border
				if e.colorIdx.Get() == idx {
					bw = uiPt(2)
					bc = p.Text
				}
				return core.Style{
					Width:        core.Pt(uiPt(20)),
					Height:       core.Pt(uiPt(20)),
					CornerRadius: uiPt(999),
					Background:   core.RGB(hex),
					BorderWidth:  bw,
					BorderColor:  bc,
					Cursor:       core.CursorPointer,
				}
			},
		})
	}

	brushSizes := []struct {
		label func(*core.Scope) string
		dot   core.Points
	}{
		{locales.EditorBrushSmall, uiPt(5)},
		{locales.EditorBrushMedium, uiPt(8)},
		{locales.EditorBrushLarge, uiPt(12)},
	}
	brushBtns := make([]core.Node, 0, len(brushSizes))
	for i, bs := range brushSizes {
		idx := i
		dot := bs.dot
		lblFn := bs.label
		brushBtns = append(brushBtns, core.View{
			LabelFunc: func() string { return lblFn(cx) },
			Tooltip:   a.tooltipFunc(func() string { return lblFn(cx) }),
			OnPress: func(core.PressEvent) {
				if t := e.activeTool.Get(); t != editorToolDraw && t != editorToolBlur && t != editorToolMosaic {
					e.activeTool.Set(editorToolDraw)
				}
				e.brushIdx.Set(idx)
			},
			StyleFunc: func() core.Style {
				p := a.roles()
				bg := core.Transparent
				if e.brushIdx.Get() == idx {
					bg = p.Active
				}
				return core.Style{
					Width:          core.Pt(uiPt(24)),
					Height:         core.Pt(uiPt(24)),
					CornerRadius:   uiPt(999),
					Background:     bg,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Cursor:         core.CursorPointer,
					Hover:          &core.Style{Background: p.Hover},
				}
			},
			Children: []core.Node{
				core.View{
					StyleFunc: func() core.Style {
						return core.Style{
							Width:        core.Pt(dot),
							Height:       core.Pt(dot),
							CornerRadius: uiPt(999),
							Background:   a.roles().Text,
						}
					},
				},
			},
		})
	}

	return core.View{
		TestID: "image-editor-toolbar",
		StyleFunc: func() core.Style {
			p := a.roles()
			return core.Style{
				Direction:   core.Row,
				Wrap:        core.Wrap,
				AlignItems:  core.AlignCenter,
				Padding:     edgesXY(uiPt(12), uiPt(8)),
				Gap:         uiPt(6),
				Background:  p.Sidebar,
				Borders:     core.Edges{Bottom: 1},
				BorderColor: p.Hairline,
			}
		},
		Children: []core.Node{
			toolBtn(lucide.Pencil, func() string { return locales.EditorToolDraw(cx) }, func() bool { return e.activeTool.Get() == editorToolDraw }, func() {
				e.activeTool.Set(editorToolDraw)
				e.cropActive.Set(false)
				e.cropRectStage.Set(core.Bounds{})
			}),
			toolBtn(lucide.Droplet, func() string { return locales.EditorToolBlur(cx) }, func() bool { return e.activeTool.Get() == editorToolBlur }, func() {
				e.activeTool.Set(editorToolBlur)
				e.cropActive.Set(false)
				e.cropRectStage.Set(core.Bounds{})
			}),
			toolBtn(lucide.Grid3x3, func() string { return locales.EditorToolMosaic(cx) }, func() bool { return e.activeTool.Get() == editorToolMosaic }, func() {
				e.activeTool.Set(editorToolMosaic)
				e.cropActive.Set(false)
				e.cropRectStage.Set(core.Bounds{})
			}),
			toolBtn(lucide.Crop, func() string { return locales.EditorToolCrop(cx) }, func() bool { return e.activeTool.Get() == editorToolCrop }, func() {
				e.activeTool.Set(editorToolCrop)
			}),
			a.adwIconButtonFunc(cx, lucide.RotateCcw, func() string { return locales.EditorRotateLeft(cx) }, nil, func() { e.rotate(false) }),
			a.adwIconButtonFunc(cx, lucide.RotateCw, func() string { return locales.EditorRotateRight(cx) }, nil, func() { e.rotate(true) }),
			core.Show{
				When: func() bool { return e.undoCount.Get() > 0 },
				Then: func(cx *core.Scope) core.Node {
					return a.adwIconButtonFunc(cx, lucide.Undo2, func() string { return locales.EditorUndo(cx) }, nil, e.undo)
				},
			},
			core.Show{
				When: func() bool { return e.activeTool.Get() == editorToolDraw },
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        uiPt(6),
							Margin:     core.Edges{Left: uiPt(6)},
						},
						Children: swatches,
					}
				},
			},
			core.Show{
				When: func() bool {
					t := e.activeTool.Get()
					return t == editorToolDraw || t == editorToolBlur || t == editorToolMosaic
				},
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        uiPt(6),
							Margin:     core.Edges{Left: uiPt(6)},
						},
						Children: brushBtns,
					}
				},
			},
			core.Show{
				When: func() bool { return e.activeTool.Get() == editorToolCrop && e.cropActive.Get() },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: uiPt(6), Margin: core.Edges{Left: uiPt(6)}},
						Children: []core.Node{
							a.adwCompactButton(cx, func() string { return locales.EditorApplyCrop(cx) }, adwButtonSuggested, e.applyCrop),
							a.adwCompactButton(cx, func() string { return locales.CommonClear(cx) }, adwButtonRegular, func() {
								e.cropActive.Set(false)
								e.cropRectStage.Set(core.Bounds{})
							}),
						},
					}
				},
			},
		},
	}

}
