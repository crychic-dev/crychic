// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/mobile"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/rtc"
	"crychic/internal/state"
)

const sysPiPSelector = "id:call-system-pip"

func setMobileLifecycle(h *desktopCallTest, lc core.Lifecycle) {
	env := phoneCallEnv()
	env.Lifecycle = lc
	h.app.SetEnvironment(env)
}

func TestCallSystemPiPHandoffAndBackgroundRelaxation(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	s := h.main
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)

	pipView := h.app.QueryMounted(sysPiPSelector)
	if len(pipView) != 1 {
		t.Fatalf("expected 1 mounted system PiP view, got %d", len(pipView))
	}
	if !pipView[0].PictureInPicture.Automatically {
		t.Fatal("auto-enter PiP should be enabled during active remote video call")
	}
	if pipView[0].PictureInPicture.Size != (core.Size{Width: 480, Height: 270}) {
		t.Fatalf("PiP size = %v, want 480x270", pipView[0].PictureInPicture.Size)
	}

	// Background without system PiP stops inline video rendering.
	setMobileLifecycle(h, core.LifecycleBackground)
	if h.media.watches != 0 {
		t.Fatalf("background embeddedStage kept %d watches", h.media.watches)
	}
	setMobileLifecycle(h, core.LifecycleActive)
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)
	opensBefore := h.media.opens

	// Transitioning to system PiP switches target immediately before Active is confirmed.
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Transitioning: true,
	})
	if got := h.a.presentation.target.Get(); got != systemPiP {
		t.Fatalf("target during Transitioning = %v, want systemPiP", got)
	}
	if h.media.watches != 1 || h.media.demand.Kind != rtc.VideoPresentationPiP || h.media.demand.MaxWidth != 480 || h.media.demand.MaxHeight != 270 {
		t.Fatalf("unexpected PiP demand: watches=%d demand=%+v", h.media.watches, h.media.demand)
	}

	// Active system PiP keeps rendering frames even in LifecycleBackground.
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: true,
	})
	setMobileLifecycle(h, core.LifecycleBackground)
	if h.a.presentation.target.Get() != systemPiP || h.media.watches != 1 || !h.media.demand.Visible {
		t.Fatalf("systemPiP dropped video in background: target=%v watches=%d demand=%+v",
			h.a.presentation.target.Get(), h.media.watches, h.media.demand)
	}
	if h.media.opens != opensBefore {
		t.Fatalf("systemPiP handoff reopened watch: before=%d after=%d", opensBefore, h.media.opens)
	}

	// Push a new frame while in background system PiP and verify the detached PiP image receives it.
	nextFrame := image.NewRGBA(image.Rect(0, 0, 16, 9))
	h.media.frame = nextFrame
	h.media.changed <- struct{}{}
	h.app.WaitUntil(time.Second, func() bool {
		vs := h.app.QueryMounted(remoteSurface)
		return len(vs) == 1 && vs[0].Image.Source.Pixels == nextFrame
	})

	// Expanding/restoring PiP returns to embeddedStage without reopening the watch.
	setMobileLifecycle(h, core.LifecycleActive)
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: false,
	})
	s.PictureInPictureControl(sysPiPSelector, "restore", 0)
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)
	if h.media.opens != opensBefore {
		t.Fatalf("restore reopened watch: before=%d after=%d", opensBefore, h.media.opens)
	}
}

func TestCallSystemPiPDismissHidesVideoOnlyUntilReturnToStage(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	s := h.main
	// Move to another room so returning to foreground does not immediately show the call stage.
	h.post(func() { h.a.selectRoom(betaRoom) })
	h.checkVideo(t, s, inAppPiP, rtc.VideoPresentationPiP)

	// Enter system PiP, then user dismisses it.
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: true,
	})
	setMobileLifecycle(h, core.LifecycleBackground)
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: false,
	})
	s.PictureInPictureControl(sysPiPSelector, "dismiss", 0)

	// Call stays active, video demand drops to zero, and auto-PiP stays disabled.
	if !h.a.activeCall.Get().Active() {
		t.Fatal("dismissing system PiP ended the call")
	}
	if h.media.watches != 0 {
		t.Fatalf("dismissed system PiP kept %d video watches", h.media.watches)
	}
	select {
	case id := <-h.media.left:
		t.Fatalf("dismissing system PiP unexpectedly left call %d", id)
	default:
	}
	if h.app.QueryMounted(sysPiPSelector)[0].PictureInPicture.Automatically {
		t.Fatal("auto-PiP remained enabled after user dismissed PiP")
	}

	// A speaker change must NOT re-open PiP or re-enable auto-PiP.
	h.change(func(st *state.ActiveCall) {
		st.Streams = append(st.Streams, state.CallStream{ID: "speaker2", MemberID: "carol", Kind: state.CallStreamCamera})
		st.Speaking = map[string]bool{"carol": true}
	})
	h.app.Advance(callSpeakerHold + 100*time.Millisecond)
	if h.a.presentation.sysPiP.Get() != systemPiPDismissed {
		t.Fatalf("speaker change cleared dismissal: phase=%v", h.a.presentation.sysPiP.Get())
	}
	if h.app.QueryMounted(sysPiPSelector)[0].PictureInPicture.Automatically {
		t.Fatal("speaker change re-enabled auto-PiP while dismissed")
	}

	// Returning to the foreground on another room does NOT clear dismissal yet.
	setMobileLifecycle(h, core.LifecycleActive)
	if h.a.presentation.sysPiP.Get() != systemPiPDismissed {
		t.Fatalf("foreground on another room cleared dismissal: phase=%v", h.a.presentation.sysPiP.Get())
	}

	// Returning to the call stage (e.g. via persistent call notification) clears dismissal and restores video.
	h.post(func() { h.a.presentation.handleCallNotificationAction(41, callNotifActionReturn) })
	if h.a.presentation.sysPiP.Get() != systemPiPIdle {
		t.Fatalf("return to stage did not clear dismissal: phase=%v", h.a.presentation.sysPiP.Get())
	}
	if !h.app.QueryMounted(sysPiPSelector)[0].PictureInPicture.Automatically {
		t.Fatal("returning to stage did not re-enable auto-PiP")
	}
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)
}

func TestCallSystemPiPRemoteActionsAndSilentExit(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	s := h.main
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: true,
	})

	actions := h.app.QueryMounted(sysPiPSelector)[0].PictureInPicture.Actions
	if len(actions) != 3 || actions[0].ID != callSystemPiPActionMic || actions[1].ID != callSystemPiPActionCamera || actions[2].ID != callSystemPiPActionHangup {
		t.Fatalf("unexpected PiP actions: %+v", actions)
	}
	if actions[0].Icon != mobile.PictureInPictureIconMic || actions[1].Icon != mobile.PictureInPictureIconCameraOff {
		t.Fatalf("unexpected initial action icons: %+v", actions)
	}

	// Mic action toggles mute and updates action icon/title.
	s.PictureInPictureAction(sysPiPSelector, callSystemPiPActionMic)
	select {
	case muted := <-h.media.mutedVal:
		if !muted {
			t.Fatal("expected mic action to mute")
		}
	case <-time.After(time.Second):
		t.Fatal("mic PiP action did not call SetMuted")
	}
	h.change(func(st *state.ActiveCall) { st.Muted = true; st.CameraOn = true })
	actions = h.app.QueryMounted(sysPiPSelector)[0].PictureInPicture.Actions
	if actions[0].Icon != mobile.PictureInPictureIconMicOff || actions[1].Icon != mobile.PictureInPictureIconCamera {
		t.Fatalf("action icons did not track call state: %+v", actions)
	}

	// Camera action triggers ToggleVideo.
	s.PictureInPictureAction(sysPiPSelector, callSystemPiPActionCamera)
	select {
	case got := <-h.media.cameraToggles:
		if got != 41 {
			t.Fatalf("camera action instance = %d, want 41", got)
		}
	case <-time.After(time.Second):
		t.Fatal("camera PiP action did not call ToggleVideo")
	}

	// Hangup action leaves the call.
	s.PictureInPictureAction(sysPiPSelector, callSystemPiPActionHangup)
	select {
	case got := <-h.media.left:
		if got != 41 {
			t.Fatalf("hangup action instance = %d, want 41", got)
		}
	case <-time.After(time.Second):
		t.Fatal("hangup PiP action did not call LeaveInstance")
	}

	// Remote video turning off while in system PiP exits PiP silently (Dismiss, not Stop).
	pipView := h.app.QueryMounted(sysPiPSelector)[0]
	h.change(func(st *state.ActiveCall) { st.Streams = nil })
	if pipView.PiPDismisses != 1 || pipView.PiPStops != 0 {
		t.Fatalf("remote video stop: dismisses=%d stops=%d, want 1, 0", pipView.PiPDismisses, pipView.PiPStops)
	}

	// Re-enter PiP with video, then end call remotely (full ActiveCall reset) -> silent dismiss and clean unmount.
	h.change(func(st *state.ActiveCall) {
		st.Streams = []state.CallStream{{ID: "remote", MemberID: "bob", Kind: state.CallStreamCamera}}
	})
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: true,
	})
	h.change(func(st *state.ActiveCall) { *st = state.ActiveCall{} })
	if pipView.PiPDismisses != 2 || pipView.PiPStops != 0 {
		t.Fatalf("remote call end: dismisses=%d stops=%d, want 2, 0", pipView.PiPDismisses, pipView.PiPStops)
	}
	if len(h.app.QueryMounted(sysPiPSelector)) != 0 {
		t.Fatal("system PiP remained mounted after call ended and dismiss settled")
	}
}

func TestCallForegroundNotificationAndDesktopIsolation(t *testing.T) {
	t.Parallel()
	// Mobile: ongoing call notification tracks room name, mute state, and actions.
	h := mobileCall(t)
	if h.media.lastNotif == nil || h.media.notifInstance != 41 {
		t.Fatalf("missing call notification: inst=%d notif=%+v", h.media.notifInstance, h.media.lastNotif)
	}
	if h.media.lastNotif.Title != "Standup" || len(h.media.lastNotif.Actions) != 2 {
		t.Fatalf("unexpected notification: %+v", h.media.lastNotif)
	}
	if h.media.lastNotif.Actions[0].ID != callSystemPiPActionMic || h.media.lastNotif.Actions[1].ID != callSystemPiPActionHangup {
		t.Fatalf("unexpected notification actions: %+v", h.media.lastNotif.Actions)
	}
	unmutedLabel := h.media.lastNotif.Actions[0].Title
	h.change(func(st *state.ActiveCall) { st.Muted = true })
	if h.media.lastNotif.Actions[0].Title == unmutedLabel {
		t.Fatalf("mute state change did not update notification mic label (%q)", unmutedLabel)
	}

	// Notification actions: mic toggles mute, stale instance is ignored, hangup leaves.
	h.post(func() { h.a.presentation.handleCallNotificationAction(999, callSystemPiPActionHangup) })
	select {
	case id := <-h.media.left:
		t.Fatalf("stale notification action left call %d", id)
	default:
	}
	h.post(func() { h.a.presentation.handleCallNotificationAction(41, callSystemPiPActionMic) })
	select {
	case muted := <-h.media.mutedVal:
		if muted {
			t.Fatal("expected mic notification action while muted to unmute")
		}
	case <-time.After(time.Second):
		t.Fatal("mic notification action did not toggle mute")
	}
	h.post(func() { h.a.presentation.handleCallNotificationAction(41, callSystemPiPActionHangup) })
	select {
	case id := <-h.media.left:
		if id != 41 {
			t.Fatalf("hangup notification action instance = %d, want 41", id)
		}
	case <-time.After(time.Second):
		t.Fatal("hangup notification action did not leave call")
	}

	// Desktop: system PiP widget must not mount; floating panel behavior stays untouched.
	d := desktopCall(t)
	if len(d.app.QueryMounted(sysPiPSelector)) != 0 {
		t.Fatal("desktop mounted mobile call-system-pip")
	}
}

type stubSystemPiPHost struct {
	starts, stops, dismisses int
}

func (s *stubSystemPiPHost) Start()   { s.starts++ }
func (s *stubSystemPiPHost) Stop()    { s.stops++ }
func (s *stubSystemPiPHost) Dismiss() { s.dismisses++ }

func TestCallSystemPiPHostAdapterPortraitAndScreenShareGuard(t *testing.T) {
	t.Parallel()
	h := mobileCall(t)
	// Portrait remote stream switches PiP aspect size to 270x480.
	h.change(func(st *state.ActiveCall) {
		st.Streams = []state.CallStream{{ID: "remote", MemberID: "bob", Kind: state.CallStreamCamera, Width: 720, Height: 1280}}
	})
	pipView := h.app.QueryMounted(sysPiPSelector)[0]
	if pipView.PictureInPicture.Size != (core.Size{Width: 270, Height: 480}) {
		t.Fatalf("portrait PiP size = %v, want 270x480", pipView.PictureInPicture.Size)
	}
	// SourceRect tracks the inline video surface bounds.
	if sr := pipView.PictureInPicture.SourceRect; sr.Size.Width <= 0 || sr.Size.Height <= 0 {
		t.Fatalf("expected non-zero SourceRect from inline stage, got %+v", sr)
	}

	// Host adapter Start -> Preparing -> Stop & ScreenShare guard.
	stub := &stubSystemPiPHost{}
	h.post(func() {
		h.a.presentation.attachSystemPiPHost(stub)
		h.a.presentation.startSystemPiP()
	})
	if stub.starts != 1 || h.a.presentation.sysPiP.Get() != systemPiPPreparing || h.a.presentation.target.Get() != systemPiP {
		t.Fatalf("startSystemPiP: starts=%d phase=%v target=%v", stub.starts, h.a.presentation.sysPiP.Get(), h.a.presentation.target.Get())
	}
	// Starting local screen share while in system PiP silently dismisses PiP and disables auto-PiP.
	h.change(func(st *state.ActiveCall) { st.ScreenSharing = true })
	if stub.dismisses != 1 || h.a.presentation.sysPiP.Get() != systemPiPIdle {
		t.Fatalf("screen share did not dismiss PiP: dismisses=%d phase=%v", stub.dismisses, h.a.presentation.sysPiP.Get())
	}
	if h.app.QueryMounted(sysPiPSelector)[0].PictureInPicture.Automatically {
		t.Fatal("auto-PiP remained enabled during local screen share")
	}
	h.post(func() { h.a.presentation.startSystemPiP() })
	if stub.starts != 1 {
		t.Fatalf("startSystemPiP started during local screen share: starts=%d", stub.starts)
	}
	// Re-enter after screen share ends, then returnToCall triggers Stop().
	h.change(func(st *state.ActiveCall) { st.ScreenSharing = false })
	h.post(func() {
		h.a.presentation.startSystemPiP()
		h.a.returnToCall(41)
	})
	if stub.starts != 2 || stub.stops != 1 {
		t.Fatalf("returnToCall while active: starts=%d stops=%d, want 2, 1", stub.starts, stub.stops)
	}
}

func iosPhoneCallEnv() core.Environment {
	env := phoneCallEnv()
	env.OS = core.OSIOS
	return env
}

func iosCall(t *testing.T) *desktopCallTest {
	t.Helper()
	st := state.NewStore()
	st.Account = state.AccountState{LoggedIn: true, Verified: true, UserID: "@alice:example.org"}
	st.Rooms[alphaRoom] = &state.Room{ID: alphaRoom, Name: "Standup"}
	st.Rooms[betaRoom] = &state.Room{ID: betaRoom, Name: "General"}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(390, 844), nsgotest.Environment(iosPhoneCallEnv()))
	app.Post(func() { a.selectRoom(alphaRoom) })
	app.Settle()
	return presentationCall(t, a, app)
}

func setIOSLifecycle(h *desktopCallTest, lc core.Lifecycle) {
	env := iosPhoneCallEnv()
	env.Lifecycle = lc
	h.app.SetEnvironment(env)
}

func TestCallSystemPiPIOSVideoCallAndForegroundReturn(t *testing.T) {
	t.Parallel()
	h := iosCall(t)
	s := h.main
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)

	pipView := h.app.QueryMounted(sysPiPSelector)[0]
	if !pipView.PictureInPicture.VideoCall {
		t.Fatal("iOS call system PiP did not request VideoCall mode")
	}
	if !pipView.PictureInPicture.Automatically {
		t.Fatal("iOS call system PiP auto-enter should be enabled")
	}
	if sr := pipView.PictureInPicture.SourceRect; sr.Size.Width <= 0 || sr.Size.Height <= 0 {
		t.Fatalf("expected non-zero SourceRect on iOS, got %+v", sr)
	}

	opensBefore := h.media.opens
	// Enter PiP -> background keeps streaming frames with single subscription.
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Transitioning: true,
	})
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: true,
	})
	setIOSLifecycle(h, core.LifecycleBackground)
	if h.a.presentation.target.Get() != systemPiP || h.media.watches != 1 {
		t.Fatalf("iOS background PiP state: target=%v watches=%d", h.a.presentation.target.Get(), h.media.watches)
	}
	nextFrame := image.NewRGBA(image.Rect(0, 0, 16, 9))
	h.media.frame = nextFrame
	h.media.changed <- struct{}{}
	h.app.WaitUntil(time.Second, func() bool {
		vs := h.app.QueryMounted(remoteSurface)
		return len(vs) == 1 && vs[0].Image.Source.Pixels == nextFrame
	})

	// Returning via Home Screen app icon (LifecycleActive) stops floating iOS PiP
	// and hands off back to embeddedStage without reopening the watch.
	setIOSLifecycle(h, core.LifecycleActive)
	if pipView.PiPStops != 1 || pipView.PiPDismisses != 0 {
		t.Fatalf("iOS foreground return: stops=%d dismisses=%d, want 1, 0", pipView.PiPStops, pipView.PiPDismisses)
	}
	h.checkVideo(t, s, embeddedStage, rtc.VideoPresentationStage)
	if h.media.opens != opensBefore {
		t.Fatalf("iOS PiP round-trip reopened watch: before=%d after=%d", opensBefore, h.media.opens)
	}

	// User closing iOS PiP (X) hides video only, keeps call alive, disables auto-PiP.
	h.post(func() { h.a.selectRoom(betaRoom) })
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: true,
	})
	setIOSLifecycle(h, core.LifecycleBackground)
	s.ReportPictureInPicture(sysPiPSelector, mobile.PictureInPictureState{
		Supported: true, Possible: true, Active: false,
	})
	s.PictureInPictureControl(sysPiPSelector, "dismiss", 0)
	if !h.a.activeCall.Get().Active() || h.media.watches != 0 {
		t.Fatalf("iOS PiP dismiss: active=%v watches=%d", h.a.activeCall.Get().Active(), h.media.watches)
	}
	if h.app.QueryMounted(sysPiPSelector)[0].PictureInPicture.Automatically {
		t.Fatal("iOS auto-PiP stayed enabled after user dismissed PiP")
	}
}
