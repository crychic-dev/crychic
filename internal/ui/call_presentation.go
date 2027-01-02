// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"image"
	"time"

	"github.com/nsgo-dev/nsgo/audio/voice"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/mobile"

	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

type callVideoTarget uint8

const (
	noCallVideo callVideoTarget = iota
	embeddedStage
	sidebarDock
	detachedStage
	floatingPiP
	inAppPiP
	systemPiP
)

type shareProtection uint8

const (
	unshared shareProtection = iota
	requesting
	verifiedExcluded
	unverified
	shareEnded
)

type callVideoWatch interface {
	Frame() *image.RGBA
	Changed() <-chan struct{}
	SetDemand(rtc.VideoDemand)
	Close()
}

type callVideoBinding struct {
	watch callVideoWatch
	owner *core.Scope
	scope *core.Scope
	frame *core.Signal[*image.RGBA]
}

type callMediaControls interface {
	SetMuted(uint64, bool)
	LeaveInstance(uint64)
	StopVideo(uint64, state.CallStreamKind)
	ToggleVideo(uint64, state.CallStreamKind, rtc.VideoOptions, func())
	SetCallNotification(uint64, *voice.Notification)
}

// CallPresentationCoordinator lives on the app scope. A surface can disappear
// without ending either the call or the user's current minimize cycle.
type CallPresentationCoordinator struct {
	app                       *App
	media                     callMediaControls
	target                    *core.Memo[callVideoTarget]
	mainMounted, minimized    *core.Signal[bool]
	inAppDismissed            *core.Signal[bool]
	inAppCorner               callPiPCorner
	detached, pip             *core.Signal[*desktop.Window]
	share                     *desktop.Window
	sysPiP                    *core.Signal[systemPiPPhase]
	sysPiPState               *core.Signal[mobile.PictureInPictureState]
	sysPiPSourceRect          *core.Signal[core.Bounds]
	sysPiPHost                systemPiPHost
	instance                  uint64
	protection                shareProtection
	pipDismissed, shareHidden bool
	// ExcludeFromCapture is only a request. No current backend confirms it
	// for the actual capture session and floating window.
	captureExcluded func(uint64) bool
	canDock         func(*core.Scope) bool
	subscribe       func(callStreamKey, rtc.VideoDemand) callVideoWatch
	videos          map[callStreamKey]*callVideoBinding
}

func (a *App) initCallPresentation(cx *core.Scope) {
	p := &CallPresentationCoordinator{
		app: a, media: a.calls,
		mainMounted: core.NewSignal(cx, false), minimized: core.NewSignal(cx, false),
		inAppDismissed: core.NewSignal(cx, false),
		detached:       core.NewSignal[*desktop.Window](cx, nil), pip: core.NewSignal[*desktop.Window](cx, nil),
		sysPiP:           core.NewSignal(cx, systemPiPIdle),
		sysPiPState:      core.NewSignal(cx, mobile.PictureInPictureState{}),
		sysPiPSourceRect: core.NewSignal(cx, core.Bounds{}),
		canDock:          desktop.CanDockPanels, videos: make(map[callStreamKey]*callVideoBinding),
		subscribe: func(key callStreamKey, d rtc.VideoDemand) callVideoWatch {
			if watch := a.calls.WatchVideo(key.instance, key.ID, "presentation", d); watch != nil {
				return watch
			}
			return nil
		},
	}
	a.presentation = p
	p.target = core.NewMemo(cx, p.videoTarget)
	core.Watch(cx, func() presentationState {
		st := a.activeCall.Get()
		return presentationState{instance: st.InstanceID, active: st.Active(), pending: st.ScreenPending, sharing: st.ScreenSharing,
			minimized: p.minimized.Get(), detached: p.detachedVisible(), remote: a.callPrimaryStream.Get().ID != "",
			desktop: desktop.IsAvailable(cx), mobile: kit.IsMobilePlatform(cx), sysPiP: p.sysPiP.Get()}
	}, p.sync)
}

func (p *CallPresentationCoordinator) bindMain(cx *core.Scope) {
	cx.Effect(func() { p.minimized.Set(desktop.Minimized(cx)) })
	// A collapsed stage can stay collapsed across room switches. Returning
	// to the room or reopening the stage starts a new dismissal cycle.
	type navigation struct{ here, collapsed bool }
	core.Watch(cx, func() navigation {
		a := p.app.activeConversation()
		here := a.activePane.Get() == paneChat && a.selectedInvite.Get() == "" && a.inCallHere(a.selectedRoom.Get())
		return navigation{here, a.callStage.Get() == callStageCollapsed}
	}, func(navigation) { p.inAppDismissed.Set(false) })
	if kit.IsMobilePlatform(cx) {
		core.Watch(cx, func() bool {
			return cx.Env().Lifecycle() == core.LifecycleActive && p.target.Get() == embeddedStage
		}, func(onStage bool) {
			if onStage {
				p.clearSystemPiPDismissal()
			}
		})
		if cx.Env().OS() == core.OSIOS {
			// On iOS, returning via the Home Screen app icon leaves PiP floating
			// over the app; exit it so the call hands off back to inline stage/PiP.
			core.Watch(cx, func() core.Lifecycle { return cx.Env().Lifecycle() }, func(lc core.Lifecycle) {
				if lc == core.LifecycleActive && p.sysPiP.GetUntracked() == systemPiPActive {
					p.stopSystemPiP()
				}
			})
		}
		p.bindCallNotification(cx)
	}
	p.mainMounted.Set(true)
	cx.Cleanup(func() { p.mainMounted.Set(false) })
}

func (p *CallPresentationCoordinator) detachedVisible() bool {
	w := p.detached.Get()
	return w != nil && w.Visible() && w.Scope() != nil && !desktop.Minimized(w.Scope())
}

func (p *CallPresentationCoordinator) externalStage() bool {
	return p != nil && (p.detachedVisible() || p.pip.Get() != nil)
}

func (p *CallPresentationCoordinator) videoTarget() callVideoTarget {
	a := p.app
	st := a.activeCall.Get()
	if !st.Active() || !st.HasVideoStreams() {
		return noCallVideo
	}
	if p.detachedVisible() {
		return detachedStage
	}
	if p.pip.Get() != nil {
		return floatingPiP
	}
	if p.systemPiPVisible() && a.callPrimaryStream.Get().ID != "" {
		return systemPiP
	}
	if !p.mainMounted.Get() || p.minimized.Get() || !a.visible() {
		return noCallVideo
	}
	if a.stagePane() != nil && (!a.isSinglePane() || a.activePane.Get() == paneChat) {
		return embeddedStage
	}
	if a.callPrimaryStream.Get().ID == "" {
		return noCallVideo
	}
	if !a.usesInAppPiP() {
		return sidebarDock
	}
	if p.inAppDismissed.Get() {
		return noCallVideo
	}
	return inAppPiP
}

type presentationState struct {
	instance                                                               uint64
	active, pending, sharing, minimized, detached, remote, desktop, mobile bool
	sysPiP                                                                 systemPiPPhase
}

func (p *CallPresentationCoordinator) sync(s presentationState) {
	if !s.active || s.instance != p.instance {
		if p.systemPiPVisibleUntracked() {
			p.dismissSystemPiP()
		}
		for key, b := range p.videos {
			if key.instance != s.instance || !s.active {
				b.scope.Dispose()
			}
		}
		p.instance = s.instance
		p.inAppCorner = callPiPCorner{}
		p.inAppDismissed.Set(false)
		p.sysPiP.Set(systemPiPIdle)
		p.sysPiPSourceRect.Set(core.Bounds{})
		p.protection = unshared
		p.pipDismissed, p.shareHidden = false, false
		p.closePiP()
		p.closeShare()
		if w := p.detached.GetUntracked(); w != nil {
			p.detached.Set(nil)
			w.Close()
		}
	}
	if s.active && s.mobile && !p.app.quitting && p.systemPiPVisibleUntracked() && (!s.remote || s.pending || s.sharing) {
		p.dismissSystemPiP()
	}
	if !s.active || !s.desktop || p.app.quitting {
		return
	}
	if !s.minimized {
		p.pipDismissed = false
	}
	switch {
	case s.pending:
		p.protection = requesting
	case s.sharing:
		p.protection = unverified
		if p.captureExcluded != nil && p.captureExcluded(s.instance) {
			p.protection = verifiedExcluded
		}
	case p.protection != unshared:
		p.protection = shareEnded
	}
	if !s.minimized || !s.remote || s.detached || p.pipDismissed || p.protection == requesting || p.protection == unverified {
		p.closePiP()
	} else if p.pip.GetUntracked() == nil {
		p.openPiP(s.instance)
	}
	if !s.pending && !s.sharing {
		p.shareHidden = false
		p.closeShare()
	} else if p.share == nil && !p.shareHidden {
		p.openShareControls(s.instance, p.canDock(p.app.appScope()))
	}
}

func (a *App) currentCall(instance uint64) bool {
	st := a.activeCall.GetUntracked()
	return !a.quitting && st.Active() && st.InstanceID == instance
}

func (a *App) callContent(build func(*core.Scope) core.Node) func(*core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		instance := core.NewMemo(cx, func() uint64 { return a.activeCall.Get().InstanceID })
		return core.Dynamic(func(cx *core.Scope) core.Node {
			instance.Get()
			return core.Untracked(cx, func() core.Node { return build(cx) })
		})
	}
}

func (a *App) callReturnPress(cx *core.Scope) func(core.PressEvent) {
	instance := a.activeCall.GetUntracked().InstanceID
	return func(core.PressEvent) {
		if !cx.Disposed() {
			a.returnToCall(instance)
		}
	}
}

// Capture at mount, never at press time. An old native menu may deliver
// its selection after a rejoin of the very same room.
func (a *App) callAction(cx *core.Scope, fn func()) func() {
	instance := a.activeCall.GetUntracked().InstanceID
	return func() {
		if !cx.Disposed() && a.currentCall(instance) {
			fn()
		}
	}
}

// A stream keeps one subscriber and one reader across surface changes. The
// receiving image can read the latest frame before its first layout pass.
func (p *CallPresentationCoordinator) bindVideo(cx *core.Scope, key callStreamKey, source callVideoTarget, d rtc.VideoDemand) *core.Signal[*image.RGBA] {
	d.Visible = true
	b := p.videos[key]
	if b == nil {
		watch := p.subscribe(key, d)
		if watch == nil {
			return nil
		}
		b = &callVideoBinding{watch: watch}
		p.videos[key] = b
		p.app.runOnApp(func(appCx *core.Scope) {
			b.scope = appCx.Child()
			b.scope.Run(func() {
				b.frame = core.NewSignal(b.scope, watch.Frame())
				b.scope.Cleanup(func() { delete(p.videos, key); watch.Close() })
				done := b.scope.Context().Done()
				go b.readFrames(done)
			})
		})
	} else {
		b.watch.SetDemand(d)
		b.frame.Set(b.watch.Frame())
	}
	b.owner = cx
	cx.Cleanup(func() {
		if b.owner != cx {
			return
		}
		b.owner = nil
		b.scope.Post(func() {
			if b.owner != nil {
				return
			}
			// A stage can mount in a later layout pass. Drop demand now so even
			// a suspended window cannot keep a decoder busy waiting for a frame.
			target := p.target.Get()
			if target != source && (target == embeddedStage || target == detachedStage || target == systemPiP) && p.app.currentCall(key.instance) {
				b.watch.SetDemand(rtc.VideoDemand{})
				b.scope.RequestAnimationFrame(func(time.Time) {
					if b.owner == nil {
						b.scope.Dispose()
					}
				})
				return
			}
			b.scope.Dispose()
		})
	})
	return b.frame
}

func (b *callVideoBinding) readFrames(done <-chan struct{}) {
	posted := make(chan struct{}, 1)
	update := func() { b.frame.Set(b.watch.Frame()); posted <- struct{}{} }
	for {
		select {
		case <-done:
			return
		case <-b.watch.Changed():
			b.scope.Post(update)
			select {
			case <-done:
				return
			case <-posted:
			}
		}
	}
}
