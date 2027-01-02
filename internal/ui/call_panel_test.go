// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/rtc"
	"crychic/internal/state"
)

func TestCallPanelMinimizeCycle(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	p := h.a.presentation
	h.minimize(true)
	s := h.surface(t, "call-panel")
	c := s.Config()
	if c.Kind != nsgotest.SurfacePanel || !c.Floating || !c.Transparent || !c.NoActivate || !c.ExcludeFromCapture || c.Width != 320 || c.Height != 180 {
		t.Fatalf("PiP options %+v", c)
	}
	pip := p.pip.Get()
	if pip.Scope().Env() == h.a.cx.Env() || pip.Scope().Disposed() {
		t.Fatal("PiP lacks environment")
	}
	h.unmount()
	h.checkVideo(t, s, floatingPiP, rtc.VideoPresentationPiP)
	h.checkMic(t, s)
	for _, w := range []int{480, 240, 320} {
		s.Press("id:call-panel-size")
		requests := s.Window()
		if got := requests[len(requests)-1].Frame; int(got.Width) != w || int(got.Height) != w*9/16 {
			t.Fatalf("preset %d: %+v", w, got)
		}
	}
	s.Press("id:call-panel-collapse")
	if !s.Exists("id:call-panel-pill") || !s.Exists("text:Standup") || s.Exists(remoteSurface) || h.media.watches != 0 {
		t.Fatal("pill still rendering video or missing status")
	}
	s.Press("id:call-panel-expand")
	h.app.Advance(videoControlsHideDelay + time.Second)
	if s.Exists("id:call-panel-controls") {
		t.Fatal("idle PiP controls remained visible")
	}
	s.Hover("id:call-panel-video")
	s.Press("id:call-panel-hide")
	h.remount()
	h.change(func(st *state.ActiveCall) { st.Speaking = map[string]bool{"bob": true} })
	if !pip.Closed() || p.pip.Get() != nil || !h.a.activeCall.Get().Active() {
		t.Fatal("hide left PiP or hung up")
	}
	h.minimize(false)
	h.post(h.a.deselectRoom)
	h.minimize(true)
	s = h.surface(t, "call-panel")
	s.Press("id:call-panel-body")
	if h.a.selectedRoom.Get() != alphaRoom {
		t.Fatal("video did not route to call")
	}
	h.minimize(false)
	h.minimize(true)
	s = h.surface(t, "call-panel")
	s.Press("id:call-panel-leave")
	select {
	case id := <-h.media.left:
		if id != 41 {
			t.Fatalf("leave %d", id)
		}
	case <-time.After(time.Second):
		t.Fatal("leave not dispatched")
	}
	h.change(func(st *state.ActiveCall) { *st = state.ActiveCall{} })
	if p.pip.Get() != nil || h.media.watches != 0 {
		t.Fatal("PiP survived hangup")
	}
}

func TestCallPanelRequiresRemote(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	h.change(func(st *state.ActiveCall) {
		st.Streams = []state.CallStream{{ID: "self", MemberID: st.LocalMemberID, Kind: state.CallStreamCamera}}
	})
	h.minimize(true)
	if h.a.presentation.pip.Get() != nil {
		t.Fatal("local echo opened PiP")
	}
	h.change(func(st *state.ActiveCall) {
		st.Streams = []state.CallStream{{ID: "remote", MemberID: "bob", Kind: state.CallStreamCamera}}
	})
	h.surface(t, "call-panel").Close()
	h.change(func(st *state.ActiveCall) { st.Streams = nil })
	h.change(func(st *state.ActiveCall) {
		st.Streams = []state.CallStream{{ID: "remote", MemberID: "bob", Kind: state.CallStreamCamera}}
	})
	if h.a.presentation.pip.Get() != nil {
		t.Fatal("dismissed PiP reopened")
	}
}
