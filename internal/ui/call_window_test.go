// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/rtc"
	"crychic/internal/state"
)

func TestCallWindowIndependentStage(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	a := h.a
	h.main.Press("id:call-stage-detach")
	stage := h.surface(t, "call-window")
	cfg := stage.Config()
	if cfg.Kind != nsgotest.SurfaceWindow || cfg.Floating || cfg.Width != 900 || cfg.Height != 600 || !h.main.Exists("id:call-bar") {
		t.Fatalf("stage %+v", cfg)
	}
	var wc *WindowController
	for _, w := range a.windows.Items() {
		if w.role == callWindow {
			wc = w
		}
	}
	h.app.SetWindowEnvironment("Standup", func(e *core.Environment) { e.Dark = true })
	if wc == nil || wc.cx == a.cx || wc.env.Roles() == a.env.Roles() || wc.window != a.presentation.detached.Get() {
		t.Fatal("missing independent call window environment")
	}
	h.change(func(s *state.ActiveCall) { s.ScreenSharing = true })
	bar := a.presentation.share
	h.unmount()
	if wc.cx.Disposed() || bar == nil || bar.Closed() {
		t.Fatal("main unmount disposed secondary surfaces")
	}
	h.checkVideo(t, stage, detachedStage, rtc.VideoPresentationStage)
	h.checkMic(t, stage)
	stage.Press("id:call-stage-stats")
	stage.Press("id:call-stats-open-details")
	if !stage.Exists("id:call-stats-dialog") {
		t.Fatal("no stats on detached window")
	}
	stage.Key("escape")
	h.remount()
	h.post(a.deselectRoom)
	stage.Close()
	h.app.Settle()
	if !wc.cx.Disposed() || !a.activeCall.Get().ScreenSharing || bar.Closed() || !h.main.Exists("id:call-dock-preview") {
		t.Fatal("close did not return the live share to the dock")
	}
	h.main.Press("id:call-dock-preview")
	h.main.Press("id:call-stage-detach")
	h.surface(t, "call-window").Press("id:call-window-dock")
	h.app.Settle()
	if a.presentation.detached.Get() != nil || !h.main.Exists("id:call-stage") {
		t.Fatal("dock did not restore stage")
	}
	h.main.Press("id:call-stage-detach")
	detached := a.presentation.detached.Get()
	h.change(func(s *state.ActiveCall) { *s = state.ActiveCall{} })
	if !detached.Closed() || !bar.Closed() || h.media.watches != 0 {
		t.Fatal("end left call surfaces or demand")
	}
}

func TestCallWindowMinimizedReturn(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	h.main.Press("id:call-stage-detach")
	stage := h.surface(t, "call-window")
	h.minimize(true)
	h.app.SetWindowEnvironment("Standup", func(e *core.Environment) { e.Minimized = true })
	pip := h.surface(t, "call-panel")
	h.checkVideo(t, pip, floatingPiP, rtc.VideoPresentationPiP)
	before := len(stage.Window())
	pip.Press("id:call-panel-body")
	if len(stage.Window()) <= before {
		t.Fatal("return did not focus the detached stage")
	}
	h.app.SetWindowEnvironment("Standup", func(e *core.Environment) { e.Minimized = false })
	h.checkVideo(t, stage, detachedStage, rtc.VideoPresentationStage)
}

func TestCallWindowLastClosePreservesCall(t *testing.T) {
	t.Parallel()
	h := desktopCall(t)
	h.app.SetTrayVisible("index:0", false)
	h.main.Press("id:call-stage-detach")
	stage := h.surface(t, "call-window")
	if h.main.Close() {
		t.Fatal("main destroyed with call stage visible")
	}
	h.app.Settle()
	h.checkVideo(t, stage, detachedStage, rtc.VideoPresentationStage)
	stage.Close()
	h.app.Settle()
	if !h.a.visible() || !h.a.activeCall.Get().Active() || h.app.Quits != 0 || !h.main.Exists("id:call-dock-preview") {
		t.Fatal("closing last stage without a tray did not restore dock")
	}
}
