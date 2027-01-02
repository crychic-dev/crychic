// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

const pipSelector = "id:call-pip"

func phoneCallEnv() core.Environment {
	return core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US", ReduceMotion: true,
		SafeArea: core.Edges{Top: 40, Left: 11, Right: 14, Bottom: 30}}
}

func mobileCall(t *testing.T) *desktopCallTest {
	t.Helper()
	st := state.NewStore()
	st.Account = state.AccountState{LoggedIn: true, Verified: true, UserID: "@alice:example.org"}
	st.Rooms[alphaRoom] = &state.Room{ID: alphaRoom, Name: "Standup"}
	st.Rooms[betaRoom] = &state.Room{ID: betaRoom, Name: "General"}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(390, 844), nsgotest.Environment(phoneCallEnv()))
	app.Post(func() { a.selectRoom(alphaRoom) })
	app.Settle()
	return presentationCall(t, a, app)
}

func TestCallPiPHandoff(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	s := h.main
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)
	h.post(h.a.deselectRoom)
	h.checkVideo(t, s, inAppPiP, rtc.VideoPresentationPiP)
	h.post(func() { h.a.selectRoom(betaRoom) })
	h.checkVideo(t, s, inAppPiP, rtc.VideoPresentationPiP)
	if s.Exists("id:call-pip-controls") || len(s.Query(remoteSurface)) != 1 || s.Exists("id:call-dock-preview") {
		t.Fatal("duplicate video or permanent PiP controls")
	}
	s.Press(pipSelector)
	s.Find("id:call-pip-controls")
	h.app.Advance(videoControlsHideDelay + kit.MotionQuick)
	if s.Exists("id:call-pip-controls") {
		t.Fatal("controls did not auto-hide")
	}
	s.Press(pipSelector)
	s.Press("id:call-pip-return")
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)
	if h.a.selectedRoom.Get() != alphaRoom || s.Exists(pipSelector) || h.media.opens != 1 {
		t.Fatalf("return: room %s, opens %d", h.a.selectedRoom.Get(), h.media.opens)
	}
	s.Press("id:call-stage-collapse")
	h.checkVideo(t, s, inAppPiP, rtc.VideoPresentationPiP)
}

func TestCallPiPSinglePaneRestore(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	h.post(func() { h.a.selectRoom(betaRoom) })
	h.main.Resize(580, 820)
	h.checkVideo(t, h.main, inAppPiP, rtc.VideoPresentationPiP)
	h.minimize(true)
	h.surface(t, "call-panel").Close()
	h.app.Settle()
	if h.media.watches != 0 || h.main.Exists(pipSelector) {
		t.Fatal("minimized window kept rendering after the panel closed")
	}
	h.minimize(false)
	h.checkVideo(t, h.main, inAppPiP, rtc.VideoPresentationPiP)
	h.main.Resize(1240, 820)
	h.checkVideo(t, h.main, sidebarDock, rtc.VideoPresentationDock)
	if h.main.Exists(pipSelector) || !h.main.Exists("id:call-dock-preview") {
		t.Fatal("wide desktop did not hand video back to the dock")
	}
}

func TestCallPiPDrag(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	h.post(func() { h.a.selectRoom(betaRoom) })
	s := h.main
	frame := func() core.Bounds { return s.Find(pipSelector).WindowFrame() }
	start := frame()
	finger := s.Touch(pipSelector, core.Point{X: 40, Y: 30})
	finger.Move(core.Point{X: 0, Y: 130})
	mid := frame()
	if !near(mid.Origin.X, start.Origin.X-40) || !near(mid.Origin.Y, start.Origin.Y+100) {
		t.Fatalf("drag %v -> %v", start, mid)
	}
	finger.Lift()
	if got := frame(); got != start || s.Exists("id:call-pip-controls") {
		t.Fatalf("reduced motion snap %v -> %v", mid, got)
	}
	env := phoneCallEnv()
	env.ReduceMotion = false
	h.app.SetEnvironment(env)
	s.Pan(pipSelector, core.Point{X: -140, Y: 400})
	released := frame()
	h.app.Advance(time.Second)
	snapped := frame()
	if !(snapped.Origin.X < released.Origin.X && snapped.Origin.Y > released.Origin.Y) {
		t.Fatalf("spring %v -> %v", released, snapped)
	}
}

func TestCallPiPFit(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	s := h.main
	h.post(func() { h.a.selectRoom(betaRoom) })
	frame := func() core.Bounds { return s.Find(pipSelector).WindowFrame() }
	env := phoneCallEnv()
	start := frame()
	bar := s.Find("id:call-bar").WindowFrame()
	if start.Origin.Y < bar.Origin.Y+bar.Size.Height || !near(start.Origin.X+start.Size.Width, 390-env.SafeArea.Right-h.a.uiPt(10)) {
		t.Fatalf("PiP %+v above bar %+v or outside safe area", start, bar)
	}
	s.Pan(pipSelector, core.Point{X: -1000, Y: 1000})
	checkBottom := func() core.Bounds {
		t.Helper()
		f := frame()
		composer := s.Find("id:chat-composer").WindowFrame()
		if !near(f.Origin.Y+f.Size.Height, composer.Origin.Y-h.a.uiPt(10)) || !near(f.Origin.X, env.SafeArea.Left+h.a.uiPt(10)) {
			t.Fatalf("PiP %+v vs composer %+v", f, composer)
		}
		return f
	}
	bottom := checkBottom()
	env.KeyboardHeight = 320
	h.app.SetEnvironment(env)
	if f := checkBottom(); f.Origin.Y >= bottom.Origin.Y || f.Origin.Y+f.Size.Height > 844-env.KeyboardHeight {
		t.Fatalf("keyboard occluded PiP: %+v", f)
	}
	env.KeyboardHeight = 0
	h.app.SetEnvironment(env)
	h.change(func(st *state.ActiveCall) {
		st.Streams = []state.CallStream{{ID: "remote", MemberID: "bob", Kind: state.CallStreamScreen, Width: 720, Height: 1280}}
	})
	if f := checkBottom(); f.Size.Height <= f.Size.Width {
		t.Fatalf("portrait: %+v", f)
	}
	h.app.Resize(660, 420)
	checkBottom()
	h.post(h.a.deselectRoom)
	if f := frame(); f.Origin.Y+f.Size.Height > s.Find("id:call-bar").WindowFrame().Origin.Y {
		t.Fatalf("covered compact strip: %+v", f)
	}
}

func TestCallPiPFold(t *testing.T) {
	t.Parallel()
	view := foldRect(0, 0, 680, 840)
	safe := core.Edges{Left: 13, Right: 9, Top: 18, Bottom: 16}
	crease := []core.Obstruction{{Frame: foldRect(0, 220, 680, 0), Horizontal: true}}
	below := fitCallPiP(view, resolveFoldLayout(view.Size, safe, core.Geometry{}), crease, 650, 1, false)
	if below.origin.Y <= 220 || below.size.Width == 0 {
		t.Fatalf("crease: %+v", below)
	}
	for _, g := range []core.Geometry{
		{Obstructions: []core.Obstruction{{Frame: foldRect(320, 0, 40, 840), Occluding: true}}},
		{Regions: []core.Region{{Frame: foldRect(0, 0, 320, 840)}, {Frame: foldRect(360, 0, 320, 840), SafeArea: core.Edges{Left: 12}}}},
	} {
		fold := resolveFoldLayout(view.Size, safe, g)
		left := fitCallPiP(view, fold, g.Obstructions, 650, 1, false)
		right := fitCallPiP(fold.second, fold, g.Obstructions, 650, 1, false)
		if left.size.Width != 148 || left.origin.X+left.travel.X+left.size.Width > 320 || right.size.Width != 148 || right.origin.X < fold.second.Origin.X || right.origin.Y+right.travel.Y+right.size.Height > 650 {
			t.Fatalf("hinge: %+v %+v", left, right)
		}
	}
}

func TestCallPiPDismiss(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	s := h.main
	h.post(func() { h.a.selectRoom(betaRoom) })
	h.change(func(st *state.ActiveCall) { st.ScreenSharing = true })
	s.Press(pipSelector)
	s.Press("id:call-pip-controls >> id:call-mic-toggle")
	select {
	case id := <-h.media.muted:
		if id != 41 {
			t.Fatalf("muted %d", id)
		}
	case <-time.After(time.Second):
		t.Fatal("mute did not respond")
	}
	s.Press("id:call-pip-hide")
	h.change(func(st *state.ActiveCall) {
		st.Streams = []state.CallStream{
			{ID: "remote", MemberID: "bob", Kind: state.CallStreamCamera},
			{ID: "second", MemberID: "charlie", Kind: state.CallStreamCamera},
		}
		st.Speaking = map[string]bool{"charlie": true}
	})
	h.app.Advance(callSpeakerHold)
	if got := h.a.callPrimaryStream.Get().ID; got != "second" {
		t.Fatalf("speaker did not change: %s", got)
	}
	if s.Exists(pipSelector) || h.media.watches != 0 || !h.a.activeCall.Get().Active() {
		t.Fatal("dismissal reopened PiP or ended the call")
	}
	s.Find("id:call-compact-leave")
	s.Find("id:call-mic-toggle")
	s.Press("id:call-compact-stop-sharing")
	if h.media.stops != 1 {
		t.Fatal("missing direct Stop Sharing")
	}
	h.change(func(st *state.ActiveCall) { st.Streams = st.Streams[:1] })
	h.post(func() { h.a.selectRoom(alphaRoom) })
	h.post(h.a.deselectRoom)
	s.Press(pipSelector)
	s.Press("id:call-pip-hide")
	h.change(func(st *state.ActiveCall) { st.InstanceID++ })
	h.checkVideo(t, s, inAppPiP, rtc.VideoPresentationPiP)
	s.Press(pipSelector)
	old := s.Touch("id:call-pip-hide", core.Point{X: 12, Y: 12})
	h.change(func(st *state.ActiveCall) { st.InstanceID++ })
	old.Lift()
	h.checkVideo(t, s, inAppPiP, rtc.VideoPresentationPiP)
	h.change(func(st *state.ActiveCall) { st.Streams = nil })
	if s.Exists(pipSelector) || h.media.watches != 0 || !s.Exists("id:call-compact-stop-sharing") {
		t.Fatal("audio-only call lost strip or kept video")
	}
}
