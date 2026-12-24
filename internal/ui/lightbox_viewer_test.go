// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/state"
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

func newViewerTestApp(t *testing.T, env core.Environment, opts ...nsgotest.Option) (*App, *nsgotest.App, []*state.Message) {
	t.Helper()
	rid := id.RoomID("!pager:example.org")
	msgs := []*state.Message{
		{EventID: "$1", RoomID: rid, MsgType: "m.image", MediaMXC: "mxc://ex/1", Body: "one.png", SenderName: "Alice"},
		{EventID: "$2", RoomID: rid, MsgType: "m.image", MediaMXC: "mxc://ex/2", Body: "two.png", SenderName: "Bob"},
		{EventID: "$3", RoomID: rid, MsgType: "m.video", MediaMXC: "mxc://ex/video", Body: "clip.mp4", SenderName: "Carol"},
		{EventID: "$4", RoomID: rid, MsgType: "m.image", MediaMXC: "mxc://ex/4", Body: "four.png", SenderName: "Dave"},
	}
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@test:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Test Room"}
		s.Timelines[rid] = msgs
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	env.Locale = "en-US"
	opts = append([]nsgotest.Option{
		nsgotest.Size(1000, 700),
		nsgotest.Environment(env),
		nsgotest.ManualFrames(),
	}, opts...)
	app := nsgotest.Start(t, a.Root, opts...)
	app.Advance(0)
	return a, app, msgs
}

var viewerTouchEnv = core.Environment{OS: core.OSLinux, Idiom: core.IdiomPhone, Pointer: core.PointerCoarse}

func openViewerTest(t *testing.T, env core.Environment, index int) (*App, *nsgotest.App, []*state.Message) {
	t.Helper()
	a, app, msgs := newViewerTestApp(t, env)
	a.lightbox.Set(lightboxTargetFromMessage(msgs[index]))
	app.Advance(time.Second)
	return a, app, msgs
}

// swipeStage drags a finger across the stage by dx points and lifts it.
func swipeStage(t *testing.T, app *nsgotest.App, dx core.Points) {
	t.Helper()
	stage := app.Find("id:lightbox-stage")
	w := stage.Frame.Size.Width
	y := stage.Frame.Size.Height / 2
	x := w/2 - dx/2
	f := app.Touch("id:lightbox-stage", core.Point{X: x, Y: y})
	f.Move(core.Point{X: x + dx*4/7, Y: y})
	f.Move(core.Point{X: x + dx, Y: y})
	f.Lift()
}

func pageTranslateX(t *testing.T, app *nsgotest.App, selector string) core.Points {
	t.Helper()
	v := app.Find(selector)
	if !v.Animated.Has(nsgotest.PropTranslateX) {
		t.Fatalf("%s has no animated TranslateX", selector)
	}
	return v.Animated.TranslateX
}

func nearPoints(a, b core.Points) bool {
	return math.Abs(float64(a-b)) <= 1.5
}

func TestLightboxSwipeFollowsFingerAndSpringsBack(t *testing.T) {
	a, app, _ := openViewerTest(t, viewerTouchEnv, 1)

	stage := app.Find("id:lightbox-stage")
	width := stage.Frame.Size.Width
	start := core.Point{X: width / 2, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - 10, Y: start.Y}) // activation slop
	f.Move(core.Point{X: start.X - 40, Y: start.Y}) // 30pt past slop
	app.Advance(0)

	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$2" {
		t.Fatalf("dragging changed target early: %+v", cur)
	}
	if got := pageTranslateX(t, app, "id:lightbox-page-current"); !nearPoints(got, -30) {
		t.Fatalf("current page offset while dragging = %v, want -30", got)
	}
	if got := pageTranslateX(t, app, "id:lightbox-page-next"); !nearPoints(got, width-30) {
		t.Fatalf("next preview offset = %v, want %v", got, width-30)
	}
	if got := pageTranslateX(t, app, "id:lightbox-page-prev"); !nearPoints(got, -width-30) {
		t.Fatalf("prev preview offset = %v, want %v", got, -width-30)
	}

	// A tiny last move keeps velocity low, then release below threshold springs back.
	f.Move(core.Point{X: start.X - 41, Y: start.Y})
	f.Lift()
	stepUntil(t, app, "pending swipe to spring back", func() bool {
		return nearPoints(pageTranslateX(t, app, "id:lightbox-page-current"), 0)
	})
	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$2" {
		t.Fatalf("short swipe changed target: %+v", cur)
	}
}

func TestLightboxSwipeSwitchesBetweenImagesAndVideo(t *testing.T) {
	a, app, _ := openViewerTest(t, viewerTouchEnv, 1)

	stage := app.Find("id:lightbox-stage")
	swipeStage(t, app, -stage.Frame.Size.Width*0.35)
	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$3" {
		t.Fatalf("target did not switch on release: %+v", cur)
	}
	if got := pageTranslateX(t, app, "id:lightbox-page-current"); got <= 0 {
		t.Fatalf("new current page started at %v, want its entering offset from the right", got)
	}
	stepUntil(t, app, "swipe left to settle on the video", func() bool {
		cur := a.lightbox.Get()
		return cur != nil && cur.EventID == "$3" && nearPoints(pageTranslateX(t, app, "id:lightbox-page-current"), 0)
	})
	if cur := a.lightbox.Get(); cur == nil || !cur.IsVideo {
		t.Fatalf("target after swipe = %+v, want video $3", cur)
	}

	// Swipe back from the video to the previous image.
	swipeStage(t, app, stage.Frame.Size.Width*0.35)
	stepUntil(t, app, "swipe right from video to settle on previous image", func() bool {
		cur := a.lightbox.Get()
		return cur != nil && cur.EventID == "$2" && nearPoints(pageTranslateX(t, app, "id:lightbox-page-current"), 0)
	})
}

func TestLightboxSwipeBoundaryDoesNotLoop(t *testing.T) {
	a, app, _ := openViewerTest(t, viewerTouchEnv, 0)

	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.35, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X + stage.Frame.Size.Width*0.2, Y: start.Y})
	f.Move(core.Point{X: start.X + stage.Frame.Size.Width*0.35, Y: start.Y})
	app.Advance(0)
	offset := pageTranslateX(t, app, "id:lightbox-page-current")
	if offset <= 0 || offset >= stage.Frame.Size.Width*0.35 {
		t.Fatalf("first item boundary offset = %v, want resisted positive offset", offset)
	}
	f.Move(core.Point{X: start.X + stage.Frame.Size.Width*0.351, Y: start.Y})
	f.Lift()
	stepUntil(t, app, "boundary swipe to spring back", func() bool {
		return nearPoints(pageTranslateX(t, app, "id:lightbox-page-current"), 0)
	})
	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$1" {
		t.Fatalf("wrapping at first item moved to %+v", cur)
	}
}

func TestLightboxSwipeIgnoresMouseAndZoomedDrag(t *testing.T) {
	env := core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Pointer: core.PointerFine}
	a, app, msgs := newViewerTestApp(t, env)
	a.lightbox.Set(lightboxTargetFromMessage(msgs[1]))
	app.Advance(time.Second)

	app.Drag("id:lightbox-stage", core.Point{X: -200}, core.Point{X: -100})
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$2" {
		t.Fatalf("mouse drag switched target to %+v", cur)
	}

	app.Press("label:Zoom in")
	app.Advance(300 * time.Millisecond)
	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.65, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.25, Y: start.Y})
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.4, Y: start.Y})
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$2" {
		t.Fatalf("zoomed touch drag switched target to %+v", cur)
	}
	if got := pageTranslateX(t, app, "id:lightbox-page-current"); !nearPoints(got, 0) {
		t.Fatalf("zoomed drag moved pager offset to %v, want 0", got)
	}
	f.Lift()
}

func TestLightboxSwipeCancelledBySecondFinger(t *testing.T) {
	a, app, _ := openViewerTest(t, viewerTouchEnv, 1)

	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.65, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - 10, Y: start.Y})
	f.Move(core.Point{X: start.X - 60, Y: start.Y})
	app.Advance(0)
	if got := pageTranslateX(t, app, "id:lightbox-page-current"); nearPoints(got, 0) {
		t.Fatalf("expected drag offset before second finger, got %v", got)
	}

	second := app.Touch("id:lightbox-stage", core.Point{X: start.X + 80, Y: start.Y})
	app.Advance(0)
	f.Lift()
	second.Lift()
	stepUntil(t, app, "multi-touch swipe to spring back", func() bool {
		return nearPoints(pageTranslateX(t, app, "id:lightbox-page-current"), 0)
	})
	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$2" {
		t.Fatalf("multi-touch drag switched target to %+v", cur)
	}
}

func TestLightboxSwipeSwitchesImmediatelyUnderReducedMotion(t *testing.T) {
	env := viewerTouchEnv
	env.ReduceMotion = true
	a, app, _ := openViewerTest(t, env, 1)

	stage := app.Find("id:lightbox-stage")
	swipeStage(t, app, -stage.Frame.Size.Width*0.35)
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.EventID != "$3" {
		t.Fatalf("reduced-motion swipe target = %+v, want $3", cur)
	}
	if got := pageTranslateX(t, app, "id:lightbox-page-current"); !nearPoints(got, 0) {
		t.Fatalf("reduced-motion offset = %v, want 0", got)
	}
}

func TestLightboxSwipeDisabledWhileEditing(t *testing.T) {
	a, app, _ := newViewerTestApp(t, viewerTouchEnv)
	data := zoomTestPNG(t, 40, 20)
	next := &lightboxTarget{Data: zoomTestPNG(t, 20, 20), DataKey: "next", GalleryIndex: 1}
	curTarget := &lightboxTarget{Data: data, DataKey: "cur", GalleryIndex: 0}
	curTarget.Gallery = []*lightboxTarget{curTarget, next}
	next.Gallery = curTarget.Gallery
	a.lightbox.Set(curTarget)
	waitUntil(t, app, "edit button visible", func() bool { return app.Exists("label:Edit image") })
	app.Press("label:Edit image")
	app.Advance(0)
	if !app.Exists("id:image-editor-toolbar") {
		t.Fatal("edit mode did not open")
	}

	stage := app.Find("id:lightbox-stage")
	start := core.Point{X: stage.Frame.Size.Width * 0.65, Y: stage.Frame.Size.Height / 2}
	f := app.Touch("id:lightbox-stage", start)
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.2, Y: start.Y})
	f.Move(core.Point{X: start.X - stage.Frame.Size.Width*0.35, Y: start.Y})
	app.Advance(0)
	if got := pageTranslateX(t, app, "id:lightbox-page-current"); !nearPoints(got, 0) {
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

func TestLightboxViewerDoublePressPinchAndWheelZoom(t *testing.T) {
	env := core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Pointer: core.PointerFine}
	_, app, _ := openViewerTest(t, env, 1)

	app.DoublePress("id:lightbox-image")
	app.Advance(300 * time.Millisecond)
	if !app.Exists("text:250%") {
		t.Fatal("double press did not zoom to 250%")
	}
	app.Press("label:Reset zoom")
	app.Advance(300 * time.Millisecond)
	if !app.Exists("text:100%") {
		t.Fatal("reset zoom did not return to 100%")
	}

	app.Pinch("id:lightbox-stage", 1, 2)
	app.Advance(0)
	if !app.Exists("text:200%") {
		t.Fatal("pinch did not zoom to 200%")
	}

	app.Press("label:Reset zoom")
	app.Advance(300 * time.Millisecond)
	app.Wheel("id:lightbox-stage", core.Point{Y: 100}, core.Modifiers{})
	app.Advance(0)
	if app.Exists("text:100%") {
		t.Fatal("wheel did not change zoom")
	}
}

func TestLightboxSwipeFollowsGalleryNavigation(t *testing.T) {
	a, app, _ := galleryTestApp(t, false)
	app.Press("label:Play video")
	app.Advance(0)
	if cur := a.lightbox.Get(); cur == nil || cur.GalleryIndex != 1 {
		t.Fatalf("gallery did not open on video: %+v", cur)
	}
	stage := app.Find("id:lightbox-stage")
	swipeStage(t, app, -stage.Frame.Size.Width*0.35)
	stepUntil(t, app, "gallery swipe to next item", func() bool {
		cur := a.lightbox.Get()
		return cur != nil && cur.GalleryIndex == 2
	})
	if cur := a.lightbox.Get(); cur == nil || cur.Caption != "again.png" {
		t.Fatalf("gallery target after swipe = %+v, want again.png", cur)
	}
}
