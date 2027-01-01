// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

const callSpeakerHold = 1500 * time.Millisecond

// A frame subscription belongs to one call, even when a member reuses the
// same stream ID. Changes to frame size or call health keep the subscription.
type callStreamKey struct {
	instance uint64
	ID       string
	Kind     state.CallStreamKind
}

type callStreamSelection struct {
	instance uint64
	share    string
	camera   string
}

func remoteVideo(localMember string, s state.CallStream) bool {
	return s.ID != "" && !s.Muted && s.MemberID != localMember
}

func speakingCamera(st state.ActiveCall, current callStreamKey) string {
	var id string
	for _, s := range st.Streams {
		if !remoteVideo(st.LocalMemberID, s) || s.Kind != state.CallStreamCamera || !st.Speaking[s.MemberID] {
			continue
		}
		if st.InstanceID == current.instance && s.ID == current.ID {
			return s.ID
		}
		if id == "" || s.ID < id {
			id = s.ID
		}
	}
	return id
}

func (sel *callStreamSelection) primary(st state.ActiveCall, pin, speaker string) callStreamKey {
	if sel.instance != st.InstanceID || !st.Active() {
		*sel = callStreamSelection{instance: st.InstanceID}
	}
	if !st.Active() {
		return callStreamKey{}
	}
	var pinned, currentShare, share, talking, previous, fallback callStreamKey
	for _, s := range st.Streams {
		if !remoteVideo(st.LocalMemberID, s) {
			continue
		}
		key := callStreamKey{instance: st.InstanceID, ID: s.ID, Kind: s.Kind}
		if s.Kind == state.CallStreamScreen {
			if pin == "stream:"+s.ID {
				pinned = key
			}
			if s.ID == sel.share {
				currentShare = key
			} else if share.ID == "" || s.ID < share.ID {
				share = key
			}
			continue
		}
		if pin == "member:"+s.MemberID {
			pinned = key
		}
		if s.ID == speaker && st.Speaking[s.MemberID] {
			talking = key
		}
		if s.ID == sel.camera {
			previous = key
		}
		if fallback.ID == "" || s.ID < fallback.ID {
			fallback = key
		}
	}
	sel.share, sel.camera = currentShare.ID, previous.ID
	for _, s := range [...]callStreamKey{pinned, currentShare, share, talking, previous, fallback} {
		if s.ID == "" {
			continue
		}
		if s.Kind == state.CallStreamCamera {
			sel.camera = s.ID
		} else {
			sel.share = s.ID
		}
		return s
	}
	return callStreamKey{}
}

// Keep the speaker timer and selection history across stage/dock switches.
func (a *App) newPrimaryCallStream(cx *core.Scope) *core.Memo[callStreamKey] {
	timer := kit.NewScopeTimer(cx)
	stable := core.NewSignal(cx, callStreamKey{})
	var candidate callStreamKey
	core.Watch(cx, func() callStreamKey {
		st := a.activeCall.Get()
		if !st.Active() {
			return callStreamKey{}
		}
		return callStreamKey{instance: st.InstanceID, ID: speakingCamera(st, candidate)}
	}, func(next callStreamKey) {
		candidate = next
		timer.Cancel()
		stable.Set(callStreamKey{})
		if next.ID != "" {
			timer.After(callSpeakerHold, func() { stable.Set(next) })
		}
	})
	var sel callStreamSelection
	return core.NewMemo(cx, func() callStreamKey {
		st := a.activeCall.Get()
		speaker := stable.Get()
		if speaker.instance != st.InstanceID {
			speaker = callStreamKey{}
		}
		return sel.primary(st, a.callPinnedTile.Get(), speaker.ID)
	})
}
