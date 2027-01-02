// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/audio/voice"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/rtc"
	"crychic/internal/state"
)

const remoteSurface = "id:call-stream-surface-remote"

type presentationMedia struct {
	muted, left           chan uint64
	mutedVal              chan bool
	cameraToggles         chan uint64
	stops, watches, opens int
	frame                 *image.RGBA
	changed               chan struct{}
	demand                rtc.VideoDemand
	lastNotif             *voice.Notification
	notifInstance         uint64
}

func (m *presentationMedia) SetMuted(instance uint64, muted bool) {
	if m.mutedVal != nil {
		select {
		case m.mutedVal <- muted:
		default:
		}
	}
	if muted {
		select {
		case m.muted <- instance:
		default:
		}
	}
}
func (m *presentationMedia) LeaveInstance(instance uint64) {
	select {
	case m.left <- instance:
	default:
	}
}
func (m *presentationMedia) StopVideo(instance uint64, kind state.CallStreamKind) {
	if instance == 41 && kind == state.CallStreamScreen {
		m.stops++
	}
}
func (m *presentationMedia) ToggleVideo(instance uint64, kind state.CallStreamKind, _ rtc.VideoOptions, _ func()) {
	if kind == state.CallStreamCamera && m.cameraToggles != nil {
		select {
		case m.cameraToggles <- instance:
		default:
		}
	}
}
func (m *presentationMedia) SetCallNotification(instance uint64, n *voice.Notification) {
	m.notifInstance = instance
	m.lastNotif = n
}
func (m *presentationMedia) Frame() *image.RGBA          { return m.frame }
func (m *presentationMedia) Changed() <-chan struct{}    { return m.changed }
func (m *presentationMedia) SetDemand(d rtc.VideoDemand) { m.demand = d }
func (m *presentationMedia) Close()                      { m.watches-- }

type desktopCallTest struct {
	a     *App
	app   *nsgotest.App
	main  *nsgotest.Surface
	media *presentationMedia
}

func desktopCall(t *testing.T) *desktopCallTest {
	t.Helper()
	a, app, _, _ := desktopChats(t, core.OSLinux)
	return presentationCall(t, a, app)
}

func presentationCall(t *testing.T, a *App, app *nsgotest.App) *desktopCallTest {
	t.Helper()
	m := &presentationMedia{muted: make(chan uint64, 2), mutedVal: make(chan bool, 4), cameraToggles: make(chan uint64, 2), left: make(chan uint64, 2), frame: image.NewRGBA(image.Rect(0, 0, 8, 4)), changed: make(chan struct{}, 1)}
	h := &desktopCallTest{a, app, app.Surface("index:0"), m}
	h.post(func() {
		p := a.presentation
		p.media = m
		p.canDock = func(*core.Scope) bool { return true }
		p.subscribe = func(key callStreamKey, d rtc.VideoDemand) callVideoWatch {
			if key.ID != "remote" {
				return nil
			}
			m.watches++
			m.opens++
			if m.watches != 1 {
				t.Errorf("concurrent watches for %v: %d", key, m.watches)
			}
			m.demand = d
			return m
		}
		a.activeCall.Set(state.ActiveCall{InstanceID: 41, AccountKey: a.activeAccountKey(), RoomID: alphaRoom, RoomName: "Standup", LocalMemberID: "alice", Phase: state.CallConnected, StartedAt: time.Now(), EchoCancellation: true,
			Capabilities: state.CallCapabilities{Audio: true, Video: true, ScreenShare: true}, Streams: []state.CallStream{{ID: "remote", MemberID: "bob", Kind: state.CallStreamScreen}}})
	})
	return h
}

func (h *desktopCallTest) post(fn func()) { h.a.postToApp(func(*core.Scope) { fn() }); h.app.Settle() }
func (h *desktopCallTest) change(fn func(*state.ActiveCall)) {
	h.post(func() { st := h.a.activeCall.GetUntracked(); fn(&st); h.a.activeCall.Set(st) })
}
func (h *desktopCallTest) minimize(on bool) {
	h.app.SetWindowEnvironment("", func(e *core.Environment) { e.Minimized = on })
}
func (h *desktopCallTest) unmount() { h.post(func() { nsgo.SetMainView(h.a.appScope(), nil) }) }
func (h *desktopCallTest) remount() { h.post(func() { nsgo.SetMainView(h.a.appScope(), h.a.Root) }) }
func (h *desktopCallTest) surface(t *testing.T, id string) *nsgotest.Surface {
	t.Helper()
	for _, s := range h.app.Surfaces() {
		if s.Exists("id:" + id) {
			return s
		}
	}
	t.Fatalf("missing %s; opened %+v", id, h.app.Opened)
	return nil
}
func (h *desktopCallTest) checkVideo(t *testing.T, s *nsgotest.Surface, target callVideoTarget, kind rtc.VideoPresentationKind) {
	t.Helper()
	m := h.media
	if got := h.a.presentation.target.Get(); got != target || m.watches != 1 || !m.demand.Visible || m.demand.Kind != kind {
		t.Fatalf("target %v, watches %d, demand %+v; want %v, %v", got, m.watches, m.demand, target, kind)
	}
	for _, other := range h.app.Surfaces() {
		if other.Config().ID != s.Config().ID && other.Exists(remoteSurface) {
			t.Fatalf("duplicate render in %+v", other.Config())
		}
	}
	pixels := func() bool { return s.Find(remoteSurface).Image.Source.Pixels == m.frame }
	if !pixels() {
		t.Fatal("handoff missed cached frame")
	}
	m.frame = image.NewRGBA(image.Rect(0, 0, 16, 8))
	m.changed <- struct{}{}
	h.app.WaitUntil(time.Second, pixels)
}
func (h *desktopCallTest) checkMic(t *testing.T, s *nsgotest.Surface) {
	t.Helper()
	s.Press("id:call-mic-toggle")
	select {
	case got := <-h.media.muted:
		if got != 41 {
			t.Fatalf("mute instance %d", got)
		}
	case <-time.After(time.Second):
		t.Fatal("mic did not respond")
	}
}

func TestCallPresentationSingleWatch(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	h.checkVideo(t, h.main, embeddedStage, rtc.VideoPresentationStage)
	h.main.BlurWindow()
	h.post(func() { h.a.deselectRoom() })
	if h.a.presentation.pip.Get() != nil || !h.main.Exists("id:call-dock-preview") {
		t.Fatal("blur or room switch opened PiP or hid dock")
	}
	h.checkVideo(t, h.main, sidebarDock, rtc.VideoPresentationDock)
	h.main.Press("id:call-dock-preview")
	h.checkVideo(t, h.main, embeddedStage, rtc.VideoPresentationStage)
	h.main.Press("id:call-stage-detach")
	stage := h.surface(t, "call-window")
	h.checkVideo(t, stage, detachedStage, rtc.VideoPresentationStage)
	h.minimize(true)
	if h.a.presentation.pip.Get() != nil {
		t.Fatal("PiP over visible stage")
	}
	stage.Close()
	h.app.Settle()
	h.checkVideo(t, h.surface(t, "call-panel"), floatingPiP, rtc.VideoPresentationPiP)
	h.minimize(false)
	h.checkVideo(t, h.main, sidebarDock, rtc.VideoPresentationDock)
	if h.media.opens != 1 {
		t.Fatalf("%d subscriptions during handoff", h.media.opens)
	}
}

func TestCallPresentationStaleControls(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	a := h.a
	var stale func()
	h.post(func() { stale = a.callAction(a.cx, a.stopSharing) })
	h.minimize(true)
	old := a.presentation.pip.Get()
	h.change(func(s *state.ActiveCall) { s.InstanceID++ })
	next := a.presentation.pip.Get()
	h.post(func() { stale(); a.presentation.dismissPiP(old, 41); a.presentation.detach(41); a.returnToCall(41) })
	if old == nil || !old.Closed() || next == nil || next.Closed() || h.media.stops != 0 || a.presentation.detached.Get() != nil {
		t.Fatal("old controls touched the new call")
	}
}
