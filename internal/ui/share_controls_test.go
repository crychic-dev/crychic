// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/state"
)

func TestShareControlsProtection(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	p := h.a.presentation
	h.minimize(true)
	pip := p.pip.Get()
	h.change(func(s *state.ActiveCall) { s.ScreenPending = true })
	if p.protection != requesting || !pip.Closed() || h.media.watches != 0 {
		t.Fatal("pending share did not hide video")
	}
	s := h.surface(t, "share-controls")
	cfg := s.Config()
	if cfg.Kind != nsgotest.SurfacePanel || cfg.Dock.Edge != core.PlaceTop || !cfg.Transparent || !cfg.NoActivate || !cfg.ExcludeFromCapture || s.Exists(remoteSurface) {
		t.Fatalf("share bar %+v", cfg)
	}
	h.change(func(s *state.ActiveCall) { s.ScreenPending = false; s.ScreenSharing = true })
	if p.protection != unverified || p.pip.Get() != nil {
		t.Fatal("capture exclusion assumed without confirmation")
	}
	bar := p.share
	h.unmount()
	if bar.Scope().Disposed() || bar.Scope().Env() == h.a.cx.Env() {
		t.Fatal("bar followed main")
	}
	h.checkMic(t, s)
	s.Press("id:share-controls-stop")
	if h.media.stops != 1 {
		t.Fatal("stop did not reach capture")
	}
	h.change(func(s *state.ActiveCall) { s.ScreenSharing = false })
	if p.protection != shareEnded || !bar.Closed() || p.pip.Get() == nil {
		t.Fatal("share end did not restore minimized PiP")
	}
	h.post(func() { p.captureExcluded = func(id uint64) bool { return id == 41 } })
	h.change(func(s *state.ActiveCall) { s.ScreenSharing = true })
	if p.protection != verifiedExcluded || p.pip.Get() == nil || p.share == nil {
		t.Fatal("confirmed exclusion blocked video")
	}
}

func TestShareControlsFallback(t *testing.T) {
	t.Parallel()
	for _, dock := range []bool{true, false} {
		t.Run(map[bool]string{true: "placement-error", false: "unsupported"}[dock], func(t *testing.T) {
			h := desktopCall(t)
			p := h.a.presentation
			h.post(func() { p.canDock = func(*core.Scope) bool { return dock } })
			h.minimize(true)
			h.change(func(s *state.ActiveCall) { s.ScreenSharing = true })
			if dock {
				failed := p.share
				h.post(func() { p.sharePlacementFailed(failed, 41); p.sharePlacementFailed(failed, 41) })
				if !failed.Closed() {
					t.Fatal("failed panel left open")
				}
			}
			s := h.surface(t, "share-controls")
			if s.Config().Kind != nsgotest.SurfaceWindow || len(h.a.windows.Items()) != 2 || s.Exists(remoteSurface) {
				t.Fatal("no independent ordinary fallback")
			}
			s.Press("id:share-controls-stop")
			if h.media.stops != 1 {
				t.Fatal("fallback failed to stop")
			}
			h.minimize(false)
			h.post(h.a.deselectRoom)
			s.Press("id:share-controls-return")
			if h.a.selectedRoom.Get() != alphaRoom {
				t.Fatal("bar did not route back")
			}
			s.Press("id:share-controls-hide")
			if p.share != nil || !h.main.Exists("id:call-screenshare-toggle") {
				t.Fatal("hide lost stop control")
			}
			h.main.Press("id:call-screenshare-toggle")
			if h.media.stops != 2 {
				t.Fatal("in-app stop failed")
			}
		})
	}
}

func TestShareControlsHiddenStopFromTray(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	h.app.SetTrayVisible("index:0", true)
	h.change(func(st *state.ActiveCall) { st.ScreenSharing = true })
	if h.main.Close() {
		t.Fatal("main destroyed despite tray")
	}
	h.app.Settle()
	h.surface(t, "share-controls").Press("id:share-controls-hide")
	if h.a.visible() || h.a.presentation.share != nil {
		t.Fatal("hide unexpectedly restored main window or kept the bar")
	}
	h.app.ClickTrayIndex(0, core.MouseButtonRight)
	h.app.ChoosePopup("Stop sharing")
	if h.media.stops != 1 {
		t.Fatal("tray failed to stop hidden share")
	}
}
