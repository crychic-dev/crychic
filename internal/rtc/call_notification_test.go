// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"testing"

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
