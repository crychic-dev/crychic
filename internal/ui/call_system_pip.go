// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/audio/voice"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/mobile"

	"crychic/internal/locales"
	"crychic/internal/rtc"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const (
	callSystemPiPActionMic    = "mic"
	callSystemPiPActionCamera = "camera"
	callSystemPiPActionHangup = "hangup"
	callNotifActionReturn     = "return"
)

type systemPiPPhase uint8

const (
	systemPiPIdle systemPiPPhase = iota
	systemPiPPreparing
	systemPiPActive
	systemPiPDismissed
)

// systemPiPHost decouples CallPresentationCoordinator's state machine from the
// underlying mobile.PictureInPicture widget ref so tests can drive transitions
// deterministically without native OS window management.
type systemPiPHost interface {
	Start()
	Stop()
	Dismiss()
}

type refSystemPiPHost struct {
	ref *core.Ref
}

func (h refSystemPiPHost) Start()   { h.ref.StartPictureInPicture() }
func (h refSystemPiPHost) Stop()    { h.ref.StopPictureInPicture() }
func (h refSystemPiPHost) Dismiss() { h.ref.DismissPictureInPicture() }

func (p *CallPresentationCoordinator) systemPiPVisible() bool {
	phase := p.sysPiP.Get()
	return phase == systemPiPPreparing || phase == systemPiPActive
}

func (p *CallPresentationCoordinator) systemPiPVisibleUntracked() bool {
	phase := p.sysPiP.GetUntracked()
	return phase == systemPiPPreparing || phase == systemPiPActive
}

func (p *CallPresentationCoordinator) attachSystemPiPHost(h systemPiPHost) {
	p.sysPiPHost = h
}

func (p *CallPresentationCoordinator) detachSystemPiPHost(h systemPiPHost) {
	if p.sysPiPHost == h {
		p.sysPiPHost = nil
	}
}

func (p *CallPresentationCoordinator) systemPiPAutoEligible(cx *core.Scope) bool {
	if !kit.IsMobilePlatform(cx) || p.app.quitting {
		return false
	}
	st := p.app.activeCall.Get()
	if !st.Active() || st.ScreenPending || st.ScreenSharing {
		return false
	}
	if p.app.callPrimaryStream.Get().ID == "" {
		return false
	}
	return p.sysPiP.Get() != systemPiPDismissed
}

func (p *CallPresentationCoordinator) startSystemPiP() {
	if p.sysPiPHost == nil {
		return
	}
	st := p.app.activeCall.GetUntracked()
	if !st.Active() || st.ScreenPending || st.ScreenSharing || p.app.callPrimaryStream.GetUntracked().ID == "" {
		return
	}
	if p.sysPiP.GetUntracked() == systemPiPIdle {
		p.sysPiP.Set(systemPiPPreparing)
	}
	p.sysPiPHost.Start()
}

func (p *CallPresentationCoordinator) stopSystemPiP() {
	if p.sysPiPHost == nil || !p.systemPiPVisibleUntracked() {
		return
	}
	p.sysPiPHost.Stop()
}

func (p *CallPresentationCoordinator) dismissSystemPiP() {
	if p.sysPiP.GetUntracked() != systemPiPDismissed {
		p.sysPiP.Set(systemPiPIdle)
	}
	if p.sysPiPHost != nil {
		p.sysPiPHost.Dismiss()
	}
}

func (p *CallPresentationCoordinator) clearSystemPiPDismissal() {
	if p.sysPiP.GetUntracked() == systemPiPDismissed {
		p.sysPiP.Set(systemPiPIdle)
	}
}

func (p *CallPresentationCoordinator) onSystemPiPState(instance uint64, s mobile.PictureInPictureState) {
	p.sysPiPState.Set(s)
	if !p.app.currentCall(instance) {
		return
	}
	switch {
	case s.Active:
		p.sysPiP.Set(systemPiPActive)
	case s.Transitioning:
		p.sysPiP.Set(systemPiPPreparing)
	default:
		cur := p.sysPiP.GetUntracked()
		if cur == systemPiPActive || cur == systemPiPPreparing {
			p.sysPiP.Set(systemPiPIdle)
		}
	}
}

func (p *CallPresentationCoordinator) onSystemPiPRestore(instance uint64) {
	if !p.app.currentCall(instance) {
		return
	}
	p.sysPiP.Set(systemPiPIdle)
	p.app.returnToCall(instance)
}

func (p *CallPresentationCoordinator) onSystemPiPDismiss(instance uint64) {
	if !p.app.currentCall(instance) {
		return
	}
	p.sysPiP.Set(systemPiPDismissed)
}

func (p *CallPresentationCoordinator) onSystemPiPAction(cx *core.Scope, instance uint64, actionID string) {
	if !p.app.currentCall(instance) {
		return
	}
	st := p.app.activeCall.GetUntracked()
	switch actionID {
	case callSystemPiPActionMic:
		if !st.PushToTalk {
			go p.media.SetMuted(instance, !st.Muted)
		}
	case callSystemPiPActionCamera:
		if st.Capabilities.Video && !st.CameraPending {
			msg := locales.CallCameraFailed(cx)
			p.media.ToggleVideo(instance, state.CallStreamCamera, p.app.cameraVideoOptions(), p.app.callFailureToast(msg))
		}
	case callSystemPiPActionHangup:
		go p.media.LeaveInstance(instance)
	}
}

func (p *CallPresentationCoordinator) handleCallNotificationAction(instance uint64, actionID string) {
	if !p.app.currentCall(instance) {
		return
	}
	st := p.app.activeCall.GetUntracked()
	switch actionID {
	case callNotifActionReturn:
		p.app.returnToCall(instance)
	case callSystemPiPActionMic:
		if !st.PushToTalk {
			go p.media.SetMuted(instance, !st.Muted)
		}
	case callSystemPiPActionHangup:
		go p.media.LeaveInstance(instance)
	}
}

func (p *CallPresentationCoordinator) bindCallNotification(cx *core.Scope) {
	a := p.app
	cx.Effect(func() {
		st := a.activeCall.Get()
		if !st.Active() {
			return
		}
		msgs := locales.For(cx)
		title := st.RoomName
		if title == "" {
			title = msgs.CallInCall()
		}
		text := msgs.CallInCall()
		switch st.Phase {
		case state.CallConnecting:
			text = msgs.CallConnecting()
		case state.CallReconnecting:
			text = msgs.CallReconnecting()
		}
		actions := make([]voice.NotificationAction, 0, 2)
		if !st.PushToTalk {
			micTitle := msgs.CallMute()
			if st.Muted {
				micTitle = msgs.CallUnmute()
			}
			actions = append(actions, voice.NotificationAction{
				ID:    callSystemPiPActionMic,
				Title: micTitle,
			})
		}
		actions = append(actions, voice.NotificationAction{
			ID:    callSystemPiPActionHangup,
			Title: msgs.CallLeave(),
		})
		p.media.SetCallNotification(st.InstanceID, &voice.Notification{
			Title:   title,
			Text:    text,
			Actions: actions,
		})
	})
}

func (a *App) systemPiPSize() core.Size {
	key := a.callPrimaryStream.Get()
	for _, s := range a.activeCall.Get().Streams {
		if s.ID == key.ID && s.Height > s.Width {
			return core.Size{Width: 270, Height: 480}
		}
	}
	return core.Size{Width: 480, Height: 270}
}

func (a *App) systemPiPActions(cx *core.Scope) []mobile.PictureInPictureAction {
	st := a.activeCall.Get()
	if !st.Active() || a.callPrimaryStream.Get().ID == "" {
		return nil
	}
	msgs := locales.For(cx)
	micTitle := msgs.CallMute()
	micIcon := mobile.PictureInPictureIconMic
	if st.Muted {
		micTitle = msgs.CallUnmute()
		micIcon = mobile.PictureInPictureIconMicOff
	}
	actions := make([]mobile.PictureInPictureAction, 0, 3)
	actions = append(actions, mobile.PictureInPictureAction{
		ID:       callSystemPiPActionMic,
		Title:    micTitle,
		Icon:     micIcon,
		Disabled: st.PushToTalk,
	})
	if st.Capabilities.Video {
		camTitle := msgs.CallCameraOn()
		camIcon := mobile.PictureInPictureIconCameraOff
		if st.CameraOn {
			camTitle = msgs.CallCameraOff()
			camIcon = mobile.PictureInPictureIconCamera
		}
		actions = append(actions, mobile.PictureInPictureAction{
			ID:       callSystemPiPActionCamera,
			Title:    camTitle,
			Icon:     camIcon,
			Disabled: st.CameraPending,
		})
	}
	actions = append(actions, mobile.PictureInPictureAction{
		ID:    callSystemPiPActionHangup,
		Title: msgs.CallLeave(),
		Icon:  mobile.PictureInPictureIconHangup,
	})
	return actions
}

func (a *App) callSystemPiP(cx *core.Scope) core.Node {
	if !kit.IsMobilePlatform(cx) {
		return nil
	}
	return core.Show{
		// Keep the detached PiP host mounted until an active/transitioning
		// system PiP finishes dismissing after a call ends, so Dismiss reaches
		// the native view before ItemDelete.
		When: func() bool {
			if a.activeCall.Get().Active() {
				return true
			}
			s := a.presentation.sysPiPState.Get()
			return s.Active || s.Transitioning
		},
		Then: func(cx *core.Scope) core.Node {
			var ref core.Ref
			host := refSystemPiPHost{ref: &ref}
			a.presentation.attachSystemPiPHost(host)
			cx.Cleanup(func() { a.presentation.detachSystemPiPHost(host) })
			return mobile.PictureInPicture{
				TestID:            "call-system-pip",
				Ref:               &ref,
				VideoCall:         true,
				SizeFunc:          a.systemPiPSize,
				SourceRectFunc:    a.presentation.sysPiPSourceRect.Get,
				AutomaticallyFunc: func() bool { return a.presentation.systemPiPAutoEligible(cx) },
				ActionsFunc:       func() []mobile.PictureInPictureAction { return a.systemPiPActions(cx) },
				OnState: func(s mobile.PictureInPictureState) {
					if !cx.Disposed() {
						a.presentation.onSystemPiPState(a.activeCall.GetUntracked().InstanceID, s)
					}
				},
				OnRestore: func() {
					if !cx.Disposed() {
						a.presentation.onSystemPiPRestore(a.activeCall.GetUntracked().InstanceID)
					}
				},
				OnDismiss: func() {
					if !cx.Disposed() {
						a.presentation.onSystemPiPDismiss(a.activeCall.GetUntracked().InstanceID)
					}
				},
				OnAction: func(actionID string) {
					if !cx.Disposed() {
						a.presentation.onSystemPiPAction(cx, a.activeCall.GetUntracked().InstanceID, actionID)
					}
				},
				Children: []core.Node{
					core.View{
						TestID: "call-system-pip-video",
						Style: core.Style{
							Width:      core.Pct(100),
							Height:     core.Pct(100),
							Background: theme.ColorRail,
							Overflow:   core.Hidden,
						},
						Children: []core.Node{
							core.Dynamic(func(cx *core.Scope) core.Node {
								st := a.activeCall.Get()
								key := a.callPrimaryStream.Get()
								if !st.Active() || key.ID == "" || key.instance != st.InstanceID {
									return nil
								}
								return a.renderCallStreamSurface(cx, key, systemPiP, rtc.VideoDemand{Kind: rtc.VideoPresentationPiP, MaxWidth: 480, MaxHeight: 270})
							}),
						},
					},
				},
			}
		},
	}
}
