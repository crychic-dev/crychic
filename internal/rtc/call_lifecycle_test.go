// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/livekit/protocol/livekit"
	"github.com/rs/zerolog"
	"maunium.net/go/mautrix/event"

	"crychic/internal/matrix"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestLeaveDuringJoinIsInstanceIsolated(t *testing.T) {
	c := NewController(zerolog.Nop())
	svc := matrix.NewLocalService(state.NewStore()).Calls()
	connecting := make(chan state.ActiveCall, 2)
	resume := make(chan struct{})
	defer close(resume)
	c.OnChange(func(st state.ActiveCall) {
		if st.Phase == state.CallConnecting {
			connecting <- st
			<-resume
		}
	})
	join := func() (state.ActiveCall, <-chan error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- c.Join(nil, svc, "alice", "!call:example.org", "Call", AudioPrefs{}) }()
		select {
		case st := <-connecting:
			return st, done
		case <-time.After(2 * time.Second):
			t.Fatal("join did not reach connecting")
		}
		return state.ActiveCall{}, nil
	}
	a, firstDone := join()
	old := c.current()
	// Hold the first teardown at audio cleanup while rejoining the same room.
	old.audioMu.Lock()
	left := make(chan struct{})
	go func() { c.Leave(); close(left) }()
	select {
	case <-old.ctx.Done():
	case <-time.After(2 * time.Second):
		old.audioMu.Unlock()
		t.Fatal("leave did not start teardown")
	}
	b, secondDone := join()
	current := c.current()
	old.audioMu.Unlock()
	select {
	case <-left:
	case <-time.After(2 * time.Second):
		t.Fatal("leave did not finish")
	}
	if a.InstanceID == 0 || b.InstanceID <= a.InstanceID || current == old {
		t.Fatalf("instance IDs: %d then %d", a.InstanceID, b.InstanceID)
	}
	old.events().quality(livekit.ConnectionQuality_LOST)
	old.events().reconnecting(true)
	old.end(event.RTCLeaveCodeLeave, errors.New("stale disconnect"))
	c.LeaveInstance(a.InstanceID)
	if st := c.State(); c.current() != current || st.InstanceID != b.InstanceID || st.Phase != state.CallConnecting || st.Quality != state.CallQualityUnknown {
		t.Fatalf("stale callbacks changed the new call: %+v", st)
	}
	// Both blocked joins can now finish in either order.
	resume <- struct{}{}
	resume <- struct{}{}
	for done, want := range map[<-chan error]error{firstDone: context.Canceled, secondDone: mxmodel.ErrRTCUnsupported} {
		select {
		case err := <-done:
			if !errors.Is(err, want) {
				t.Fatalf("join error = %v, want %v", err, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("join did not finish")
		}
	}
	if st := c.State(); st.InstanceID != b.InstanceID || st.Phase != state.CallFailed || st.Failure != state.CallFailureServer {
		t.Fatalf("second join failure = %+v", st)
	}
}
