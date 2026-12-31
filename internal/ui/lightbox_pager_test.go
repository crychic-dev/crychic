// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/media"
)

func TestLightboxSwipeOffsetResistsAtEdges(t *testing.T) {
	const width core.Points = 100
	if got := lightboxSwipeOffset(-50, width, true, true); got != -50 {
		t.Fatalf("inside offset = %v, want -50", got)
	}
	past := lightboxSwipeOffset(-160, width, true, true)
	if past >= -100 || past <= -160 {
		t.Fatalf("past end offset = %v, want resisted between -160 and -100", past)
	}
	resisted := lightboxSwipeOffset(60, width, false, true)
	if resisted <= 0 || resisted >= 60 {
		t.Fatalf("missing prev offset = %v, want resisted between 0 and 60", resisted)
	}
	resisted = lightboxSwipeOffset(-60, width, true, false)
	if resisted >= 0 || resisted <= -60 {
		t.Fatalf("missing next offset = %v, want resisted between 0 and -60", resisted)
	}
	if got := lightboxSwipeOffset(-50, 0, true, true); got != 0 {
		t.Fatalf("zero width offset = %v, want 0", got)
	}
}

func TestLightboxSwipeCommit(t *testing.T) {
	const width core.Points = 400
	cases := []struct {
		name    string
		dx      core.Points
		vx      core.Points
		canPrev bool
		canNext bool
		want    lightboxPageStep
	}{
		{"short slow drag", -40, 0, true, true, lightboxStepNone},
		{"past distance next", -120, 0, true, true, lightboxStepNext},
		{"past distance prev", 120, 0, true, true, lightboxStepPrev},
		{"fast flick next", -30, -900, true, true, lightboxStepNext},
		{"fast flick prev", 30, 900, true, true, lightboxStepPrev},
		{"flick below minimum", -12, -2000, true, true, lightboxStepNone},
		{"no next neighbor", -200, 0, true, false, lightboxStepNone},
		{"no prev neighbor", 200, 0, false, true, lightboxStepNone},
		{"drag away from available next", 200, 0, false, true, lightboxStepNone},
		{"drag away from available prev", -200, 0, true, false, lightboxStepNone},
	}
	for _, tc := range cases {
		if got := lightboxSwipeCommit(tc.dx, tc.vx, width, tc.canPrev, tc.canNext); got != tc.want {
			t.Errorf("%s: commit(%v, %v) = %v, want %v", tc.name, tc.dx, tc.vx, got, tc.want)
		}
	}
}

var lightboxSwipeTouchEnv = core.Environment{
	OS: core.OSAndroid, Idiom: core.IdiomPhone, Pointer: core.PointerCoarse, Locale: "en-US",
}

func lightboxSwipeGallery(t *testing.T, n int) []*lightboxTarget {
	t.Helper()
	gallery := make([]*lightboxTarget, n)
	for i := range gallery {
		gallery[i] = &lightboxTarget{
			Data: zoomTestPNG(t, 80+i, 60), DataKey: fmt.Sprint("swipe-page-", i), ReadOnly: true,
		}
	}
	for i := range gallery {
		gallery[i].Gallery = gallery
		gallery[i].GalleryIndex = i
	}
	return gallery
}

func openLightboxSwipeGallery(t *testing.T, env core.Environment, gallery []*lightboxTarget, index int, opts ...nsgotest.Option) (*App, *nsgotest.App) {
	t.Helper()
	a, app, _ := newLightboxFullscreenApp(t, env, opts...)
	if env.Idiom == core.IdiomPhone {
		app.Resize(390, 844)
	}
	a.lightbox.Set(gallery[index])
	stepUntil(t, app, "gallery picture", func() bool { return app.Exists("id:lightbox-picture") })
	app.Advance(motionNav)
	return a, app
}

// swipeLightboxStage drags a finger across the stage by dx points and lifts it.
func swipeLightboxStage(t *testing.T, app *nsgotest.App, dx core.Points) {
	t.Helper()
	stage := app.Find("id:lightbox-stage")
	w, h := stage.Frame.Size.Width, stage.Frame.Size.Height
	y := h / 2
	x := w/2 - dx/2
	f := app.Touch("id:lightbox-stage", core.Point{X: x, Y: y})
	f.Move(core.Point{X: x + dx*4/7, Y: y})
	f.Move(core.Point{X: x + dx, Y: y})
	f.Lift()
}

func lightboxPageTranslateX(t *testing.T, app *nsgotest.App, selector string) core.Points {
	t.Helper()
	v := app.Find(selector)
	if !v.Animated.Has(nsgotest.PropTranslateX) {
		t.Fatalf("%s has no animated TranslateX", selector)
	}
	return v.Animated.TranslateX
}

func nearLightboxPoints(a, b core.Points) bool {
	return math.Abs(float64(a-b)) <= 1.5
}

func lightboxPageAtRest(t *testing.T, app *nsgotest.App, selector string) bool {
	t.Helper()
	return lightboxPageTranslateX(t, app, selector) == 0
}

func TestLightboxSwipeFollowsFingerAndSpringsBack(t *testing.T) {
	a, app := openLightboxSwipeGallery(t, lightboxSwipeTouchEnv, lightboxSwipeGallery(t, 3), 1)

	stage := app.Find("id:lightbox-stage")
	width := stage.Frame.Size.Width
	start := core.Point{X: width / 2, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - 10, Y: start.Y}) // activation slop
	f.Move(core.Point{X: start.X - 40, Y: start.Y}) // 30pt past slop
	app.Advance(0)

	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 1 {
		t.Fatalf("dragging changed target early: %+v", cur)
	}
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-current"); !nearLightboxPoints(got, -30) {
		t.Fatalf("current page offset while dragging = %v, want -30", got)
	}
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-next"); !nearLightboxPoints(got, width-30) {
		t.Fatalf("next preview offset = %v, want %v", got, width-30)
	}
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-prev"); !nearLightboxPoints(got, -width-30) {
		t.Fatalf("prev preview offset = %v, want %v", got, -width-30)
	}

	// A tiny last move keeps velocity low, then release below threshold springs back.
	f.Move(core.Point{X: start.X - 41, Y: start.Y})
	f.Lift()
	stepUntil(t, app, "pending swipe to spring back", func() bool {
		return lightboxPageAtRest(t, app, "id:lightbox-page-current")
	})
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 1 {
		t.Fatalf("short swipe changed target: %+v", cur)
	}
}

func TestLightboxSwipeSwitchesBetweenImagesAndVideo(t *testing.T) {
	gallery := lightboxSwipeGallery(t, 3)
	gallery[2] = &lightboxTarget{
		IsVideo: true, MXC: "mxc://ex/video", MIME: "video/webm", ReadOnly: true,
		Thumb: media.Ref{MXC: "mxc://ex/poster"},
	}
	for i := range gallery {
		gallery[i].Gallery = gallery
		gallery[i].GalleryIndex = i
	}
	a, app := openLightboxSwipeGallery(t, lightboxSwipeTouchEnv, gallery, 1, nsgotest.ManualFrames())

	stage := app.Find("id:lightbox-stage")
	swipeLightboxStage(t, app, -stage.Frame.Size.Width*0.35)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 2 {
		t.Fatalf("target did not switch on release: %+v", cur)
	}
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-current"); got <= 0 {
		t.Fatalf("new current page started at %v, want its entering offset from the right", got)
	}
	stepUntil(t, app, "swipe left to settle on the video", func() bool {
		cur := a.lightbox.Get()
		return cur != nil && cur.GalleryIndex == 2 && lightboxPageAtRest(t, app, "id:lightbox-page-current")
	})
	if cur := a.lightbox.Get(); cur == nil || !cur.IsVideo {
		t.Fatalf("target after swipe = %+v, want video", cur)
	}

	// Swipe back from the video to the previous image.
	swipeLightboxStage(t, app, stage.Frame.Size.Width*0.35)
	stepUntil(t, app, "swipe right from video to settle on previous image", func() bool {
		cur := a.lightbox.Get()
		return cur != nil && cur.GalleryIndex == 1 && lightboxPageAtRest(t, app, "id:lightbox-page-current")
	})
}

func TestLightboxSwipeNeighborVideoIsPosterOnly(t *testing.T) {
	gallery := lightboxSwipeGallery(t, 3)
	gallery[2] = &lightboxTarget{
		IsVideo: true, MXC: "mxc://ex/video", MIME: "video/webm", ReadOnly: true,
		Thumb: media.Ref{MXC: "mxc://ex/poster"},
	}
	for i := range gallery {
		gallery[i].Gallery = gallery
		gallery[i].GalleryIndex = i
	}
	_, app := openLightboxSwipeGallery(t, lightboxSwipeTouchEnv, gallery, 1)
	app.Advance(0)
	if !app.Exists("id:lightbox-page-next") {
		t.Fatal("next neighbor page was not laid out")
	}
	if players := app.QueryMounted("id:video-surface"); len(players) != 0 {
		t.Fatalf("neighbor video preview mounted %d video players", len(players))
	}
}

func TestLightboxSwipeBoundaryDoesNotLoop(t *testing.T) {
	a, app := openLightboxSwipeGallery(t, lightboxSwipeTouchEnv, lightboxSwipeGallery(t, 3), 0)

	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.35, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X + stage.Frame.Size.Width*0.2, Y: start.Y})
	f.Move(core.Point{X: start.X + stage.Frame.Size.Width*0.35, Y: start.Y})
	app.Advance(0)
	offset := lightboxPageTranslateX(t, app, "id:lightbox-page-current")
	if offset <= 0 || offset >= stage.Frame.Size.Width*0.35 {
		t.Fatalf("first item boundary offset = %v, want resisted positive offset", offset)
	}
	f.Move(core.Point{X: start.X + stage.Frame.Size.Width*0.351, Y: start.Y})
	f.Lift()
	stepUntil(t, app, "boundary swipe to spring back", func() bool {
		return lightboxPageAtRest(t, app, "id:lightbox-page-current")
	})
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 0 {
		t.Fatalf("wrapping at first item moved to %+v", cur)
	}
}

func TestLightboxSwipeIgnoresMouseAndZoomedDrag(t *testing.T) {
	env := core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Pointer: core.PointerFine, Locale: "en-US"}
	gallery := lightboxSwipeGallery(t, 3)
	a, app := openLightboxSwipeGallery(t, env, gallery, 1)

	app.Drag("id:lightbox-stage", core.Point{X: -200}, core.Point{X: -100})
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 1 {
		t.Fatalf("mouse drag switched target to %+v", cur)
	}
	app.TouchpadScroll("id:lightbox-stage", core.Point{X: -200}, core.Point{X: -40}, core.Point{X: -40})
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 1 {
		t.Fatalf("touchpad scroll switched target to %+v", cur)
	}

	app.Press("label:Zoom in")
	app.Advance(300 * time.Millisecond)
	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.65, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.25, Y: start.Y})
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.4, Y: start.Y})
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 1 {
		t.Fatalf("zoomed touch drag switched target to %+v", cur)
	}
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-current"); !nearLightboxPoints(got, 0) {
		t.Fatalf("zoomed drag moved pager offset to %v, want 0", got)
	}
	f.Lift()
}

func TestLightboxSwipeCancelledBySecondFinger(t *testing.T) {
	a, app := openLightboxSwipeGallery(t, lightboxSwipeTouchEnv, lightboxSwipeGallery(t, 3), 1)

	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.65, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - 10, Y: start.Y})
	f.Move(core.Point{X: start.X - 60, Y: start.Y})
	app.Advance(0)
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-current"); nearLightboxPoints(got, 0) {
		t.Fatalf("expected drag offset before second finger, got %v", got)
	}

	second := app.Touch("id:lightbox-stage", core.Point{X: start.X + 80, Y: start.Y})
	app.Advance(0)
	f.Lift()
	second.Lift()
	stepUntil(t, app, "multi-touch swipe to spring back", func() bool {
		return lightboxPageAtRest(t, app, "id:lightbox-page-current")
	})
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 1 {
		t.Fatalf("multi-touch drag switched target to %+v", cur)
	}
}

func TestLightboxSwipeSwitchesImmediatelyUnderReducedMotion(t *testing.T) {
	env := lightboxSwipeTouchEnv
	env.ReduceMotion = true
	a, app := openLightboxSwipeGallery(t, env, lightboxSwipeGallery(t, 3), 1)

	stage := app.Find("id:lightbox-stage")
	swipeLightboxStage(t, app, -stage.Frame.Size.Width*0.35)
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 2 {
		t.Fatalf("reduced-motion swipe target = %+v, want gallery index 2", cur)
	}
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-current"); !nearLightboxPoints(got, 0) {
		t.Fatalf("reduced-motion offset = %v, want 0", got)
	}
}

func TestLightboxSwipeDisabledWhileEditing(t *testing.T) {
	env := core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Pointer: core.PointerCoarse, Locale: "en-US"}
	gallery := lightboxSwipeGallery(t, 2)
	for _, target := range gallery {
		target.ReadOnly = false
	}
	a, app := openLightboxSwipeGallery(t, env, gallery, 0)
	if !app.Exists("label:Edit image") {
		t.Fatal("edit button did not appear")
	}
	app.Press("label:Edit image")
	app.Advance(0)
	if !app.Exists("id:image-editor-toolbar") {
		t.Fatal("edit mode did not open")
	}

	curTarget := a.lightbox.Get()
	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.65, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.2, Y: start.Y})
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.35, Y: start.Y})
	app.Advance(0)
	if got := lightboxPageTranslateX(t, app, "id:lightbox-page-current"); !nearLightboxPoints(got, 0) {
		t.Fatalf("edit-mode drag moved pager offset to %v, want 0", got)
	}
	f.Lift()
	app.Advance(0)
	if a.lightbox.Get() != curTarget {
		t.Fatal("edit-mode drag switched the lightbox target")
	}
	if !app.Exists("id:image-editor-toolbar") {
		t.Fatal("edit mode closed during drag")
	}
	app.Press("text:Done")
	waitUntil(t, app, "edited image saved", func() bool {
		cur := a.lightbox.Get()
		return cur != nil && cur != curTarget && strings.HasPrefix(cur.DataKey, "edited-")
	})
}

func TestLightboxSwipeShowsNeighborPreviewWhileTargetLoads(t *testing.T) {
	a, app := openLightboxSwipeGallery(t, lightboxSwipeTouchEnv, lightboxSwipeGallery(t, 3), 1, nsgotest.ManualFrames())
	stage := app.Find("id:lightbox-stage")
	swipeLightboxStage(t, app, -stage.Frame.Size.Width*0.35)
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 2 {
		t.Fatalf("target = %+v, want gallery index 2", cur)
	}
	if !app.Exists("id:lightbox-picture") {
		t.Fatal("new current page has no picture while it loads")
	}
	if src := app.Find("id:lightbox-picture").Image.Source; src.Pixels == nil {
		t.Fatal("new current page did not reuse the neighbor preview pixels while its original loads")
	}
}

func TestLightboxSwipeDefersLoadingRingUntilSettled(t *testing.T) {
	pngBytes := encodeUITestPNG(t, 80, 60)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/download/") {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer func() {
		unblock()
		srv.Close()
	}()

	a, app, _ := newLightboxFullscreenApp(t, lightboxSwipeTouchEnv, nsgotest.ManualFrames())
	app.Resize(390, 844)
	mm := media.New(testMediaSession(srv.URL), nil)
	a.mediaMgrFn = func() *media.Manager { return mm }

	gallery := make([]*lightboxTarget, 3)
	for i := range gallery {
		mxc := id.ContentURIString(fmt.Sprintf("mxc://example.org/ring-%d", i))
		gallery[i] = &lightboxTarget{
			MXC: mxc, MIME: "image/png", ReadOnly: true,
			Thumb: media.Ref{MXC: mxc, MIME: "image/png", Use: media.Inline, Size: 256},
		}
	}
	for i := range gallery {
		gallery[i].Gallery = gallery
		gallery[i].GalleryIndex = i
	}
	if _, err := mm.Fetch(context.Background(), gallery[1].Thumb); err != nil {
		t.Fatal(err)
	}
	a.lightbox.Set(gallery[1])
	stepUntil(t, app, "current thumbnail", func() bool {
		if !app.Exists("id:lightbox-picture") {
			return false
		}
		src := app.Find("id:lightbox-picture").Image.Source
		return src.Pixels != nil || len(src.Data) > 0
	})
	app.Advance(motionNav)

	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.65, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - 10, Y: start.Y})
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.3, Y: start.Y})
	app.Advance(0)
	if app.Exists("id:lightbox-original-progress") {
		t.Fatal("loading ring showed while a swipe was in progress")
	}
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.36, Y: start.Y})
	f.Lift()
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 2 {
		t.Fatalf("target after swipe = %+v, want gallery index 2", cur)
	}
	if app.Exists("id:lightbox-original-progress") {
		t.Fatal("loading ring showed immediately after the swipe target switch")
	}
	stepUntil(t, app, "swipe to settle on the next image", func() bool {
		return lightboxPageAtRest(t, app, "id:lightbox-page-current")
	})
	if app.Exists("id:lightbox-original-progress") {
		t.Fatal("loading ring flashed right after the swipe settled")
	}
	app.Advance(indicatorDelay + 16*time.Millisecond)
	if !app.Exists("id:lightbox-original-progress") {
		t.Fatal("loading ring did not appear after the delay while the original still loaded")
	}
	unblock()
}
