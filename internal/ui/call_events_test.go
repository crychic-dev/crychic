// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/state"
)

func TestCallEventsStayUngroupedAndRenderInTimeline(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!call:example.org")
	now := time.Now()
	raw := []*state.Message{
		{EventID: "$s1", RoomID: rid, Sender: "@alice:example.org", SenderName: "Alice", IsStatus: true, StatusKind: state.StatusMemberJoined, Timestamp: now},
		{EventID: "$s2", RoomID: rid, Sender: "@bob:example.org", SenderName: "Bob", IsStatus: true, StatusKind: state.StatusMemberJoined, Timestamp: now.Add(time.Second)},
		{EventID: "$c1", RoomID: rid, Sender: "@alice:example.org", SenderName: "Alice", IsStatus: true, StatusKind: state.StatusCallVideoInvite, Timestamp: now.Add(2 * time.Second)},
		{EventID: "$c2", RoomID: rid, Sender: "@bob:example.org", SenderName: "Bob", IsStatus: true, StatusKind: state.StatusCallAnswered, Timestamp: now.Add(3 * time.Second)},
		{EventID: "$c3", RoomID: rid, Sender: "@bob:example.org", SenderName: "Bob", IsStatus: true, StatusKind: state.StatusCallEnded, Timestamp: now.Add(4 * time.Second)},
		{EventID: "$c4", RoomID: rid, Sender: "@alice:example.org", SenderName: "Alice", IsStatus: true, StatusKind: state.StatusCallMissed, Timestamp: now.Add(5 * time.Second)},
	}

	model := buildChatTimelineModel(chatTimelineSource{RoomID: rid, Raw: raw})
	if len(model.Rows) != 6 {
		t.Fatalf("got %d rows, want 6 individual rows (call events must not collapse)", len(model.Rows))
	}
	for i := 2; i < 6; i++ {
		if model.Rows[i].Kind != chatRowStatus {
			t.Fatalf("row %d kind = %v, want chatRowStatus", i, model.Rows[i].Kind)
		}
	}

	st := loggedInStoreForI18nTest()
	st.WithLock(func(s *state.Store) {
		s.Rooms[rid] = &state.Room{
			ID:   rid,
			Name: "Call Room",
		}
		s.Timelines[rid] = raw[2:]
		s.TimelineRev[rid] = 1
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	a.selectRoom(rid)
	app.Advance(0)

	if got := len(app.Query("id:status-call-icon")); got != 4 {
		t.Fatalf("got %d status-call-icon views, want 4", got)
	}
	texts := app.Texts()
	if !slices.ContainsFunc(texts, func(s string) bool { return strings.Contains(s, "started a video call") }) {
		t.Fatalf("expected video call invite text in %v", texts)
	}
}
