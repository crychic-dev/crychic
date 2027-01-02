// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/state"
)

func TestSpoilerCaption(t *testing.T) {
	t.Parallel()
	t.Run("normal", func(t *testing.T) { testSpoilerCaption(t, false) })
	t.Run("reduced", func(t *testing.T) { testSpoilerCaption(t, true) })
}

func testSpoilerCaption(t *testing.T, reduceMotion bool) {
	const rid = id.RoomID("!club:example.org")
	m := &state.Message{
		RoomID: rid, EventID: "$ending", Sender: "@bob:example.org", SenderName: "Bob", MsgType: "m.image",
		MediaMXC: "mxc://example.org/ending", MediaWidth: 360, MediaHeight: 240, MediaFilename: "frame.png", MediaSpoiler: state.MediaSpoiler{Marked: true},
		Body:          "First the red umbrella, then the door.",
		FormattedBody: `First <span data-mx-spoiler="hint"><strong>the red</strong> <a href="https://example.org">umbrella</a></span>, then <span data-mx-spoiler>the door</span>.`,
	}
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@alice:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Film club", HistoryStart: state.HistoryReached}
		s.UpsertMessageLocked(rid, m)
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(800, 760), nsgotest.Environment(core.Environment{ReduceMotion: reduceMotion}))
	app.Settle()
	masked := func(text string) bool { return app.Span("text:"+text).Background.Color != 0 }
	if !masked("the red") || !masked("umbrella") || !masked("the door") {
		t.Fatal("initially visible spoiler")
	}
	before := app.Find("label:Reveal spoiler").WindowFrame()
	app.Press("text:umbrella")
	app.Settle()
	if masked("the red") || masked("umbrella") || !masked("the door") || app.Find("label:Reveal spoiler").WindowFrame() != before {
		t.Fatal("caption reveal affected other spans, media or layout")
	}
	app.Press("label:Reveal spoiler")
	if reduceMotion && app.Exists("label:Reveal spoiler") {
		t.Fatal("reveal waited for animation")
	}
	app.Settle()
	if !masked("the door") || masked("the red") || app.Find("label:View image").WindowFrame() != before {
		t.Fatal("media reveal affected caption or layout")
	}
	a.selectedRoom.Set("")
	app.Settle()
	a.selectedRoom.Set(rid)
	app.Settle()
	if !masked("the red") || !app.Exists("label:Reveal spoiler") {
		t.Fatal("spoiler remained open after leaving the room")
	}
}
