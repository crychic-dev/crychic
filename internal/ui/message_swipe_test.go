// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

const swipeRow = "id:chat-timeline-scroll >> id:message-row"

func newMessageSwipeApp(t *testing.T, rtl bool) (*App, *nsgotest.App) {
	t.Helper()
	const rid = id.RoomID("!lobby:example.org")
	env := mobileTestEnv()
	env.RTL = rtl
	if rtl {
		env.Locale = "ar-XB"
	}
	a, app := newMobileFullScreenTestApp(t, env, 390, 844, func(s *state.Store) {
		s.Account.UserID = "@alice:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Lobby"}
		s.Timelines[rid] = openTestMessages(rid, 1)
	})
	a.selectRoom(rid)
	app.Settle()
	return a, app
}

func TestMessageSwipeSystemEdges(t *testing.T) {
	t.Parallel()
	a, app := newMessageSwipeApp(t, true)
	a.savePrefs(func(p *config.Preferences) { p.SwipeRight = config.SwipeReact })
	size := app.Find(swipeRow).Frame.Size
	for _, x := range []core.Points{size.Width - 3, 3} {
		f := app.Touch(swipeRow, core.Point{X: x, Y: size.Height / 2})
		f.Move(core.Point{X: size.Width / 2, Y: size.Height / 2})
		f.Lift()
		app.Settle()
		if a.composer.replyTo.Get() != nil || app.Exists("id:message-reaction-picker") {
			t.Fatalf("edge swipe at %v triggered a message action", x)
		}
	}
}

func TestMessageSwipeSettings(t *testing.T) {
	t.Parallel()
	a, app := newMessageSwipeApp(t, false)
	a.openSettingsTab("general")
	app.Settle()
	app.Press("id:settings-swipe-left >> text:React")
	app.Press("id:settings-swipe-right >> text:Reply")
	app.Settle()
	if p := a.prefsStore.Get(); p.SwipeLeft != config.SwipeReact || p.SwipeRight != config.SwipeReply {
		t.Fatalf("swipes = %q, %q", p.SwipeLeft, p.SwipeRight)
	}
	app.Press("id:settings-swipe-left >> text:Off")
	app.Settle()
	if p := a.prefsStore.Get(); p.SwipeLeft != config.SwipeDisabled || p.SwipeRight != config.SwipeReply {
		t.Fatalf("after disabling left = %q, %q", p.SwipeLeft, p.SwipeRight)
	}
}

func TestMessageSwipePhysicalDirections(t *testing.T) {
	t.Parallel()
	a, app := newMessageSwipeApp(t, true)
	if !a.chatRootScope().Env().RTL() {
		t.Fatal("expected RTL layout")
	}
	a.savePrefs(func(p *config.Preferences) { p.SwipeRight = config.SwipeReact })
	size := app.Find(swipeRow).Frame.Size
	start := core.Point{X: size.Width / 2, Y: size.Height / 2}
	f := app.Touch(swipeRow, start)
	f.Move(core.Point{X: start.X + 90, Y: start.Y})
	app.Advance(0)
	indicator := app.Find("id:message-swipe-react-indicator")
	if indicator.Frame.Origin.X >= start.X || app.Exists("id:message-reaction-picker") {
		t.Fatal("right pull should preview reactions on the left until release")
	}
	f.Lift()
	app.Settle()
	app.Find("id:message-reaction-picker")
	if a.composer.replyTo.Get() != nil {
		t.Fatal("reaction swipe also started a reply")
	}
	app.Key("escape")
	app.Settle()
	a.savePrefs(func(p *config.Preferences) { p.SwipeLeft = config.SwipeReact; p.SwipeRight = config.SwipeReply })
	app.TouchpadScroll(swipeRow, core.Point{}, core.Point{X: 35}, core.Point{X: 35})
	app.Settle()
	if a.composer.replyTo.Get() == nil {
		t.Fatal("new right swipe action did not apply to the mounted row")
	}
	app.TouchpadScroll(swipeRow, core.Point{}, core.Point{X: -35}, core.Point{X: -35})
	app.Settle()
	app.Find("id:message-reaction-picker")
}

func TestMessageSwipeGuards(t *testing.T) {
	t.Parallel()
	a, app := newMessageSwipeApp(t, false)
	swipe := func(dx core.Points) {
		app.TouchpadScroll(swipeRow, core.Point{}, core.Point{X: dx}, core.Point{X: dx})
		app.Settle()
	}
	checkIdle := func() {
		t.Helper()
		if a.composer.replyTo.Get() != nil || app.Exists("id:message-reaction-picker") {
			t.Fatal("unavailable action committed")
		}
	}
	a.savePrefs(func(p *config.Preferences) { p.SwipeLeft = config.SwipeDisabled; p.SwipeRight = config.SwipeDisabled })
	swipe(-40)
	swipe(40)
	checkIdle()
	a.savePrefs(func(p *config.Preferences) { p.SwipeLeft = config.SwipeReply; p.SwipeRight = config.SwipeReact })
	size := app.Find(swipeRow).Frame.Size
	start := core.Point{X: size.Width / 2, Y: size.Height / 2}
	f := app.Touch(swipeRow, start)
	f.Move(core.Point{X: start.X - 90, Y: start.Y})
	app.Advance(0)
	app.Find("id:message-swipe-reply-indicator")
	serviceFor(a).CanSendMessagesFn = withoutContext(func(id.RoomID) bool { return false })
	f.Lift()
	app.Settle()
	checkIdle()
	swipe(-40)
	checkIdle()
	// The reaction menu stays available when only sending messages is blocked.
	swipe(40)
	app.Find("id:message-reaction-picker")
	if app.Exists("label:More reactions") {
		t.Fatal("reaction swipe opened the context menu")
	}
	const reaction = "\U0001F600"
	app.Press("id:message-reaction-picker >> text:" + reaction)
	app.Settle()
	if recent := a.accountPrefs().Get().RecentReactions; app.Exists("id:message-reaction-picker") || len(recent) == 0 || recent[0] != reaction {
		t.Fatal("selecting a reaction did not apply it and close the picker")
	}
	serviceFor(a).CanSendMessagesFn = nil
	rid := a.selectedRoom.Get()
	var eventID id.EventID
	a.store.WithRLock(func(s *state.Store) { eventID = s.Timelines[rid][0].EventID })
	a.startMessageSelection(nil, eventID)
	app.Settle()
	swipe(40)
	checkIdle()
	a.clearMessageSelection()
	a.store.WithLock(func(s *state.Store) { s.LeftRooms[rid] = &state.LeftRoom{Room: state.Room{ID: rid}} })
	swipe(40)
	swipe(-40)
	checkIdle()
}

func TestMessageSwipeThreadRoot(t *testing.T) {
	t.Parallel()
	a, app := newMessageSwipeApp(t, false)
	rid := a.selectedRoom.Get()
	var root id.EventID
	a.store.WithLock(func(s *state.Store) {
		msg := s.Timelines[rid][0]
		root = msg.EventID
		tt := s.OpenThreadLocked(rid, mxmodel.MainPaneID, root)
		tt.Messages, tt.HistoryStart = []*state.Message{msg}, state.HistoryReached
	})
	a.savePrefs(func(p *config.Preferences) { p.SwipeRight = config.SwipeReply })
	a.openThread(rid, root)
	app.Settle()
	app.TouchpadScroll("id:thread-timeline-scroll >> id:message-row", core.Point{}, core.Point{X: 40}, core.Point{X: 40})
	app.Settle()
	if got := a.threadComposer.replyTo.Get(); got == nil || got.EventID != root || a.composer.replyTo.Get() != nil {
		t.Fatal("thread root swipe must reply in the thread only")
	}
}
