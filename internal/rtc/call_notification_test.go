// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/audio/voice"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/rs/zerolog"
)

func TestCallVoiceNotificationAndActionDispatch(t *testing.T) {
	ctl := NewController(zerolog.Nop())
	var gotInstance uint64
	var gotAction string
	ctl.OnNotificationAction(func(instanceID uint64, actionID string) {
		gotInstance = instanceID
		gotAction = actionID
	})

	var rootCx *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rootCx = cx
		return core.View{}
	}, nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))

	k := &call{instanceID: 7, ctl: ctl}
	ctl.mu.Lock()
	ctl.call = k
	ctl.mu.Unlock()

	initial := &voice.Notification{
		Title: "Standup",
		Text:  "In call",
		Actions: []voice.NotificationAction{
			{ID: "mic", Title: "Mute"},
			{ID: "hangup", Title: "Leave call"},
		},
	}
	ctl.SetCallNotification(7, initial)

	var sess *voice.Session
	var openErr error
	app.Post(func() {
		sess, openErr = voice.Open(rootCx, voice.Config{
			Notification: k.notification,
			OnNotificationAction: func(action string) {
				ctl.handleNotificationAction(k.instanceID, action)
			},
		})
	})
	app.Settle()
	if openErr != nil {
		t.Fatalf("voice.Open: %v", openErr)
	}
	k.audioMu.Lock()
	k.voice = sess
	k.audioMu.Unlock()

	got := app.VoiceNotification()
	if got == nil || got.Title != "Standup" || len(got.Actions) != 2 || got.Actions[0].Title != "Mute" {
		t.Fatalf("initial VoiceNotification = %+v", got)
	}

	// Updating notification propagates to the active voice.Session.
	ctl.SetCallNotification(7, &voice.Notification{
		Title: "Standup",
		Text:  "In call",
		Actions: []voice.NotificationAction{
			{ID: "mic", Title: "Unmute"},
			{ID: "hangup", Title: "Leave call"},
		},
	})
	got = app.VoiceNotification()
	if got == nil || len(got.Actions) != 2 || got.Actions[0].Title != "Unmute" {
		t.Fatalf("updated VoiceNotification = %+v", got)
	}

	// Action triggers callback for matching instance and ignores stale instance.
	app.TriggerVoiceNotificationAction("return")
	if gotInstance != 7 || gotAction != "return" {
		t.Fatalf("got (%d, %q), want (7, %q)", gotInstance, gotAction, "return")
	}

	ctl.mu.Lock()
	ctl.call = &call{instanceID: 8, ctl: ctl}
	ctl.mu.Unlock()
	gotInstance, gotAction = 0, ""
	app.TriggerVoiceNotificationAction("hangup")
	if gotInstance != 0 || gotAction != "" {
		t.Fatalf("stale instance dispatched (%d, %q)", gotInstance, gotAction)
	}
}

func TestSetCallNotificationDuringOpenAudioDoesNotDeadlock(t *testing.T) {
	ctl := NewController(zerolog.Nop())

	var rootCx *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rootCx = cx
		return core.View{}
	}, nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	app.Settle()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	k := &call{
		instanceID: 9,
		ctl:        ctl,
		ctx:        ctx,
		cancel:     cancel,
		out:        make(chan []byte, sendQueue),
	}
	ctl.mu.Lock()
	ctl.call = k
	ctl.mu.Unlock()
	defer func() {
		k.teardown("leave")
	}()

	// Queue a UI-goroutine SetCallNotification callback ahead of openAudio's
	// cx.Post (matching bindCallNotification's Effect running on the UI engine
	// while Join/openAudio is already blocked in openVoice).
	updated := &voice.Notification{
		Title: "Standup",
		Text:  "Connecting…",
		Actions: []voice.NotificationAction{
			{ID: "mic", Title: "Mute"},
			{ID: "hangup", Title: "Leave call"},
		},
	}
	app.Post(func() {
		ctl.SetCallNotification(9, updated)
	})

	openDone := make(chan error, 1)
	go func() {
		openDone <- k.openAudio(rootCx, AudioPrefs{})
	}()

	// Wait until openAudio holds audioOpenMu and has released audioMu to wait
	// on cx.Post inside openVoice.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if !k.audioOpenMu.TryLock() {
			break
		}
		k.audioOpenMu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("openAudio did not acquire audioOpenMu")
		}
		time.Sleep(time.Millisecond)
	}
	// Give openAudio time to pass its initial audioMu snapshot and enqueue cx.Post.
	time.Sleep(10 * time.Millisecond)

	settleDone := make(chan struct{})
	go func() {
		defer close(settleDone)
		app.Settle()
	}()

	select {
	case <-settleDone:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("SetCallNotification deadlocked with openAudio on UI goroutine")
	}

	select {
	case err := <-openDone:
		if err != nil {
			t.Fatalf("openAudio: %v", err)
		}
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("openAudio did not complete after UI notification update")
	}

	got := app.VoiceNotification()
	if got == nil || got.Title != "Standup" || got.Text != "Connecting…" || len(got.Actions) != 2 {
		t.Fatalf("VoiceNotification after concurrent openAudio = %+v", got)
	}
}
