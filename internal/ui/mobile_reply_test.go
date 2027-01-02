// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

func TestMobileMessageSwipeToReply(t *testing.T) {
	t.Parallel()
	const rid = id.RoomID("!lobby:example.org")
	messages := openTestMessages(rid, 1)
	a, app := newMobileFullScreenTestApp(t, mobileTestEnv(), 320, 568, func(s *state.Store) {
		s.Account.UserID = "@alice:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Lobby"}
		s.Timelines[rid] = messages
	})
	a.selectRoom(rid)
	app.Settle()

	const row = "id:chat-timeline-scroll >> id:message-row"
	size := app.Find(row).Frame.Size
	start := core.Point{X: size.Width * 3 / 4, Y: size.Height / 2}
	swipe := func(distance core.Points) {
		finger := app.Touch(row, start)
		finger.Move(core.Point{X: start.X - 16, Y: start.Y})
		finger.Move(core.Point{X: start.X - distance, Y: start.Y})
		app.Advance(500 * time.Millisecond)
		if a.hasSelectedMessages() || a.composer.replyTo.Get() != nil {
			t.Fatal("holding a swipe selected the message or started a reply before release")
		}
		finger.Lift()
		app.Settle()
	}
	swipe(30)
	if a.composer.replyTo.Get() != nil {
		t.Fatal("short swipe started a reply")
	}
	swipe(96)
	if reply := a.composer.replyTo.Get(); reply == nil || reply.EventID != messages[0].EventID {
		t.Fatal("swiping left did not reply to the touched message")
	}
}
