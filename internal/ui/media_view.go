// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"container/list"
	"context"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/ui/kit"
)

// mediaSource is where pictures come from and what their views share.
type mediaSource struct {
	State *mediaState
	// Media is the cache of the account shown, nil without one. It subscribes
	// the caller to account switches.
	Media func() backend.Media
	// RetryGen changes when failed fetches are worth another try.
	RetryGen *core.Signal[uint64]
}

type mediaRequest struct {
	mgr backend.Media
	ref mxmedia.Ref
}

// A resource keeps its last result across ref and account changes.
type fetchedMedia struct {
	request mediaRequest
	media   *mxmedia.Image
}

const maxMediaAutoRetries = 3

// mediaHandle tracks one picture through the shared media cache: the cached
// picture at once on the first frame, else a fetch.
type mediaHandle struct {
	src      mediaSource
	svc      func() backend.Service
	ref      func() mxmedia.Ref
	fallback func() mxmedia.Ref
	res      *core.Resource[fetchedMedia]
	retry    func()
	// progress is the running fetch's bytes so far, of total when known.
	progress *core.Signal[mediaProgress]
}

type mediaProgress struct{ done, total int64 }

func (h *mediaHandle) mediaManager() backend.Media {
	if h.svc != nil {
		if s := h.svc(); s != nil {
			return s.Media()
		}
		return nil
	}
	return h.src.Media()
}

func (h *mediaHandle) request() mediaRequest {
	return mediaRequest{mgr: h.mediaManager(), ref: h.ref()}
}

// trackMedia tracks the picture ref names. fallback, when set, names an
// already-cached picture good enough to show instead, so ref is not fetched
// while it is cached.
func (src mediaSource) trackMedia(cx *core.Scope, ref, fallback func() mxmedia.Ref) *mediaHandle {
	return src.trackMediaFor(cx, nil, ref, fallback)
}

func (src mediaSource) trackMediaFor(cx *core.Scope, svc func() backend.Service, ref, fallback func() mxmedia.Ref) *mediaHandle {
	h := &mediaHandle{src: src, svc: svc, ref: ref, fallback: fallback, progress: core.NewSignal(cx, mediaProgress{})}
	request := core.NewMemo(cx, h.request)
	key := func() (mediaRequest, bool) {
		r := request.Get()
		return r, r.ref.MXC != "" && r.mgr != nil && !src.State.vectors.ready(h.cached(r))
	}
	h.res = core.NewResource(
		cx, key,
		func(ctx context.Context, r mediaRequest, _ core.ResourceInfo) (fetchedMedia, error) {
			progress := func(done, total int64) {
				cx.Post(func() {
					if ctx.Err() == nil && h.request() == r {
						h.progress.Set(mediaProgress{done, total})
					}
				})
			}
			progress(0, 0)
			mi, err := r.mgr.FetchWithProgress(ctx, r.ref, progress)
			if err == nil && mi != nil && mi.SVG != nil {
				src.State.vectors.parse(mi)
			}
			return fetchedMedia{request: r, media: mi}, err
		},
	)
	h.retry = retryFailedResource(cx, h.res, key, src.RetryGen, maxMediaAutoRetries, func(r mediaRequest) (time.Duration, bool) {
		return r.mgr.RetryAfter(r.ref)
	})
	return h
}

func (h *mediaHandle) cached(r mediaRequest) *mxmedia.Image {
	if r.mgr == nil {
		return nil
	}
	if mi := r.mgr.Peek(r.ref); mi != nil {
		return mi
	}
	if h.fallback != nil {
		return r.mgr.Peek(h.fallback())
	}
	return nil
}

// Current returns the picture to show, or nil while there is none.
func (h *mediaHandle) Current() *mxmedia.Image {
	r := h.request()
	if mi := h.cached(r); h.src.State.vectors.ready(mi) {
		return mi
	}
	if got, ok := h.res.Get(); ok && got.media != nil && got.request == r {
		return got.media
	}
	return nil
}

// Loading reports whether the picture is being fetched.
func (h *mediaHandle) Loading() bool { return h.res.Loading() }

// mediaFailedIcon marks a picture whose fetch failed.
func mediaFailedIcon(size core.Points) func(*core.Scope) core.Node {
	return mediaFailedIconFunc(func() core.Points { return size })
}

func mediaFailedIconFunc(size func() core.Points) func(*core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		return core.Icon{
			SVG:       lucide.ImageOff(),
			LabelFunc: func() string { return locales.ModalImageFailed(cx) },
			StyleFunc: func() core.Style { return core.Style{FontSize: size(), Color: kit.Roles(cx).TextFaint} },
		}
	}
}

// LoadingRing shows the fetch's progress, spinning until its size is known.
func (h *mediaHandle) LoadingRing(size, lineWidth core.Points, tint func() core.Color) core.Node {
	return mediaProgressRing(h.progress.Get, size, lineWidth, tint)
}

func mediaProgressRing(progress func() mediaProgress, size, lineWidth core.Points, tint func() core.Color) core.Node {
	return nsui.ProgressRing{
		Value: func() float32 {
			p := progress()
			if p.total <= 0 {
				return 0
			}
			return min(100, float32(p.done)*100/float32(p.total))
		},
		Indeterminate: func() bool { return progress().total <= 0 },
		Size:          size,
		LineWidth:     lineWidth,
		Tint:          tint,
	}
}

// mediaViewSpec says how a picture is drawn.
type mediaViewSpec struct {
	// FadeKey identifies a recycled slot's request. Only a picture arriving
	// after a wait for the same key should fade in.
	FadeKey func() mediaRequest
	Fit     core.ResizeMode
	Style   core.Style
	// Backdrop, when it reports true, draws an SVG picture on a light board
	// in dark ink: documents are mostly drawn for white paper and vanish on
	// a dark theme. Without it an SVG draws on what is behind it, and
	// currentColor follows the theme's text.
	Backdrop func() bool
	// Loading shows while the picture is fetched; Placeholder shows when
	// there is no picture and, without Loading, while it is fetched.
	// Failed, when set, replaces Placeholder once the fetch has failed.
	Loading     func(*core.Scope) core.Node
	Placeholder func(*core.Scope) core.Node
	Failed      func(*core.Scope) core.Node
}

const pictureFadeDuration = 180 * time.Millisecond

// Failed reports whether the last fetch failed and none is running.
func (h *mediaHandle) Failed() bool { return h.res.Err() != nil && !h.Loading() }

// Retry clears any negative-cache backoff for the current ref and fetches it
// again immediately.
func (h *mediaHandle) Retry() {
	if h == nil || h.Loading() {
		return
	}
	if mgr := h.mediaManager(); mgr != nil {
		mgr.ClearFailure(h.ref())
	}
	h.retry()
}

// Shown reports whether View draws a picture, for a placeholder kept
// mounted beside it to hide.
func (h *mediaHandle) Shown() bool {
	raster, vector := h.src.pictureParts(h.Current)
	return raster() != nil || vector() != nil
}

// View draws the tracked picture as spec says.
func (h *mediaHandle) View(spec mediaViewSpec) core.Node {
	empty := spec.Placeholder
	if spec.Failed != nil {
		placeholder := empty
		empty = func(*core.Scope) core.Node {
			return core.Show{When: h.Failed, Then: spec.Failed, Else: placeholder}
		}
	}
	if spec.Loading != nil {
		placeholder := empty
		empty = func(cx *core.Scope) core.Node {
			return core.Show{When: kit.DelayedIndicator(cx, h.Loading), Then: spec.Loading, Else: placeholder}
		}
	}
	return h.src.pictureView(h.Current, spec, empty)
}

// pictureView draws the picture current returns, or empty while there is
// none: an SVG drawn to pixels at its box's size (vectorPixelsView), anything
// else as an image. Only the lightbox draws SVG as vectors, for zooming.
//
// The image stays mounted, hidden while there is no bitmap to show, so a
// list cell reused for another picture updates it in place instead of
// building it again.
func (src mediaSource) pictureView(current func() *mxmedia.Image, spec mediaViewSpec, empty func(*core.Scope) core.Node) core.Node {
	raster, vector := src.pictureParts(current)
	image := core.Func(func(cx *core.Scope) core.Node {
		// Until the picture decodes, its box shows a faint fill in place,
		// as GTK's pictures do while loading.
		loaded := core.NewSignal(cx, false)
		showFill := kit.DelayedIndicator(cx, func() bool {
			mi := raster()
			return mi != nil && (len(mi.Still) > 0 || len(mi.Animated) > 0) && !loaded.Get()
		})

		// Replacing a raster within one request must not interrupt its fade.
		hasRaster := core.NewMemo(cx, func() bool { return raster() != nil })
		opacity := core.NewAnimatedValue(cx, 1)
		animStyle := &core.AnimatedStyle{Opacity: opacity}
		var previous mediaRequest
		firstRun := true
		cx.Effect(func() {
			has := hasRaster.Get()
			var key mediaRequest
			if spec.FadeKey != nil {
				key = spec.FadeKey()
			}
			fade := !firstRun && key == previous
			firstRun, previous = false, key
			cx.Untrack(func() {
				if !has {
					opacity.Set(0)
					return
				}
				if !fade || cx.Env().ReduceMotion() {
					opacity.Set(1)
					return
				}
				opacity.Set(0)
				cx.StartAnimation(core.Timing(opacity, 1, core.TimingConfig{
					Duration: pictureFadeDuration,
					Easing:   core.BezierEasing(core.EaseOut),
				}), nil)
			})
		})

		return core.Image{
			SourceFunc: func() core.ImageSource { return mediaImageSource(raster()) },
			// A still picture's bytes may hold an animation it does not play.
			StillFunc:  func() bool { mi := raster(); return mi != nil && mi.Still != nil },
			ResizeMode: spec.Fit,
			StyleFunc: func() core.Style {
				st := spec.Style
				if raster() == nil {
					st.Display = core.DisplayNone
				} else {
					if showFill() && st.Background == 0 {
						st.Background = kit.Roles(cx).Hover
					}
					if st.Animated == nil {
						st.Animated = animStyle
					}
				}
				return st
			},
			OnLoadStart: func() { loaded.Set(false) },
			OnLoad:      func(core.Size) { loaded.Set(true) },
		}
	})
	nodes := core.Group{
		image,
		core.Show{
			When: func() bool { return vector() != nil },
			Then: func(cx *core.Scope) core.Node { return src.vectorPixelsView(cx, current, vector, spec) },
		},
	}
	if empty != nil {
		nodes = append(nodes, core.Show{When: func() bool { return raster() == nil && vector() == nil }, Then: empty})
	}
	return nodes
}

// pictureParts splits the picture current returns into the bitmap an image
// shows and the parsed SVG drawn to pixels; neither while an SVG is unparsed.
func (src mediaSource) pictureParts(current func() *mxmedia.Image) (raster func() *mxmedia.Image, vector func() *core.SVG) {
	raster = func() *mxmedia.Image {
		if mi := current(); mi != nil && mi.SVG == nil {
			return mi
		}
		return nil
	}
	vector = func() *core.SVG {
		mi := current()
		if mi == nil || mi.SVG == nil {
			return nil
		}
		doc, _ := src.State.vectors.peek(mi)
		return doc
	}
	return raster, vector
}

// Colors of the board SVG pictures with a backdrop draw on: Catppuccin
// Latte's base and text, whichever theme is shown.
var (
	vectorBoard = core.RGB(0xeff1f5)
	vectorInk   = core.RGB(0x4c4f69)
)

// vectorView draws doc fitted to spec.Style's box: within it for Contain,
// covering it for Cover.
func vectorView(cx *core.Scope, doc func() *core.SVG, spec mediaViewSpec) core.Node {
	backdrop := func() bool { return spec.Backdrop != nil && spec.Backdrop() }
	ink := func() core.Color {
		if backdrop() {
			return vectorInk
		}
		return kit.Roles(cx).Text
	}
	style := func() core.Style {
		st := spec.Style
		st.Color = ink()
		if backdrop() {
			st.Background = vectorBoard
		}
		return st
	}
	if spec.Fit != core.Cover {
		return core.SVGView{SVGFunc: doc, StyleFunc: style}
	}
	return core.Canvas{
		StyleFunc: style,
		Draw: func(d *core.Drawing, size core.Size) {
			svg := doc()
			w, h := float32(size.Width), float32(size.Height)
			x, y, dw, dh := float32(0), float32(0), w, h
			if sw, sh := svg.Size(); sw > 0 && sh > 0 {
				scale := max(w/float32(sw), h/float32(sh))
				dw, dh = float32(sw)*scale, float32(sh)*scale
				x, y = (w-dw)/2, (h-dh)/2
			}
			d.Save().BeginPath().Rect(0, 0, w, h).Clip()
			d.SetFillColor(ink()).DrawSVGIn(svg, x, y, dw, dh)
			d.Restore()
		},
	}
}

func mediaImageSource(mi *mxmedia.Image) core.ImageSource {
	switch {
	case mi == nil:
		return core.ImageSource{}
	case len(mi.Animated) > 0:
		return core.ImageSource{Data: mi.Animated}
	case len(mi.Still) > 0:
		return core.ImageSource{Data: mi.Still}
	case mi.RGBA != nil:
		return core.ImageSource{Pixels: mi.RGBA, Version: 1, Frozen: true}
	}
	return core.ImageSource{}
}

// maxVectorDocs bounds the parsed SVG documents kept for display.
const maxVectorDocs = 128

// mediaState holds what pictures share across views.
type mediaState struct {
	vectors vectorDocs
	rasters vectorRasters
}

func (m *mediaState) clear() {
	m.vectors.clear()
	m.rasters.clear()
}

// vectorDocs keeps the parsed documents of SVG pictures, keyed by the
// picture holding the source, so each parses once and off the UI thread.
type vectorDocs struct {
	mu    sync.Mutex
	order list.List
	docs  map[*mxmedia.Image]*list.Element
}

type vectorDoc struct {
	media *mxmedia.Image
	svg   *core.SVG // nil when the document does not parse
}

func (v *vectorDocs) clear() {
	v.mu.Lock()
	v.order.Init()
	clear(v.docs)
	v.mu.Unlock()
}

// peek returns mi's parsed document and whether mi was parsed at all.
func (v *vectorDocs) peek(mi *mxmedia.Image) (*core.SVG, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	el, ok := v.docs[mi]
	if !ok {
		return nil, false
	}
	v.order.MoveToFront(el)
	doc, ok := el.Value.(*vectorDoc)
	if !ok {
		return nil, false
	}
	return doc.svg, true
}

// ready reports whether mi can be drawn now: a bitmap or animation, or an
// SVG already parsed.
func (v *vectorDocs) ready(mi *mxmedia.Image) bool {
	if mi == nil {
		return false
	}
	if mi.SVG == nil {
		return true
	}
	_, ok := v.peek(mi)
	return ok
}

// parse returns mi's parsed document, parsing it unless that was done
// before. It blocks, so callers run it off the UI thread.
func (v *vectorDocs) parse(mi *mxmedia.Image) *core.SVG {
	if doc, ok := v.peek(mi); ok {
		return doc
	}
	doc := parseVector(mi.SVG)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.docs == nil {
		v.docs = make(map[*mxmedia.Image]*list.Element)
	}
	if _, ok := v.docs[mi]; !ok {
		v.docs[mi] = v.order.PushFront(&vectorDoc{media: mi, svg: doc})
	}
	for v.order.Len() > maxVectorDocs {
		if old, ok := v.order.Remove(v.order.Back()).(*vectorDoc); ok {
			delete(v.docs, old.media)
		}
	}
	return doc
}

// parseVector parses an SVG document from the network. A document the
// parser cannot handle shows as a missing picture rather than taking the
// app down.
func parseVector(src []byte) (doc *core.SVG) {
	defer func() {
		if recover() != nil {
			doc = nil
		}
	}()
	doc, err := core.ParseSVG(src)
	if err != nil {
		return nil
	}
	return doc
}
