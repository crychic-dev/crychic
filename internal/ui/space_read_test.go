// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func setSpaceRoomUnread(rt *railTest, spaceID id.RoomID, unread bool) {
	rt.st.WithLock(func(st *state.Store) {
		room := st.Rooms["!lobby:example.org"]
		if unread {
			room.UnreadMessages = 1
		} else {
			room.UnreadMessages = 0
		}
		st.SpaceEdges[spaceID] = []id.RoomID{room.ID}
		st.RebuildSpacesLocked()
	})
	rt.a.NotifyStateChanged()
}

func TestSpaceRailMarkAsRead(t *testing.T) {
	t.Parallel()
	rt := newRailTest(t, 2)
	alpha := id.RoomID("!alpha:example.org")
	setSpaceRoomUnread(rt, alpha, true)
	rt.app.Settle()

	// A space without unread rooms keeps the item visible but disabled.
	rt.app.RightClick("label:Beta")
	rt.app.Settle()
	if !rt.app.Find("label:Mark as Read").Props.Disabled {
		t.Fatal("read space enabled Mark as Read")
	}
	rt.app.Key("escape")
	rt.app.Settle()

	calls := make(chan id.RoomID, 2)
	release := make(chan struct{})
	serviceFor(rt.a).MarkSpaceReadFn = func(_ context.Context, spaceID id.RoomID) (mxmodel.SpaceReadResult, error) {
		calls <- spaceID
		<-release
		setSpaceRoomUnread(rt, alpha, false)
		return mxmodel.SpaceReadResult{MarkedRooms: 1}, nil
	}

	rt.app.RightClick("label:Alpha")
	rt.app.Settle()
	if rt.app.Find("label:Mark as Read").Props.Disabled {
		t.Fatal("unread space disabled Mark as Read")
	}
	rt.app.Press("label:Mark as Read")
	rt.app.Settle()
	select {
	case got := <-calls:
		if got != alpha {
			t.Fatalf("marked space = %s, want %s", got, alpha)
		}
	case <-time.After(uiWaitLimit):
		t.Fatal("Mark as Read did not start")
	}
	waitUntil(t, rt.app, "space read progress", func() bool {
		return rt.app.Exists("id:space-read-progress")
	})

	// While running, the action stays visible but disabled and progress stays shown.
	rt.app.RightClick("label:Alpha")
	rt.app.Settle()
	if !rt.app.Find("label:Mark as Read").Props.Disabled {
		t.Fatal("running space enabled Mark as Read")
	}
	rt.app.Key("escape")
	rt.app.Settle()
	if !rt.app.Exists("id:space-read-progress") {
		t.Fatal("progress disappeared while the action was running")
	}

	close(release)
	waitUntil(t, rt.app, "marked toast", func() bool {
		return rt.app.Exists("text:Marked as read")
	})
	waitUntil(t, rt.app, "progress cleared", func() bool {
		return !rt.app.Exists("id:space-read-progress")
	})
	rt.app.RightClick("label:Alpha")
	rt.app.Settle()
	if !rt.app.Find("label:Mark as Read").Props.Disabled {
		t.Fatal("read space enabled Mark as Read after marking")
	}
}

func TestSpaceRailMarkAsReadHomeAndDMs(t *testing.T) {
	t.Parallel()
	rt := newRailTest(t, 1)
	rt.app.RightClick("label:Home")
	rt.app.Settle()
	if !rt.app.Find("label:Mark as Read").Props.Disabled {
		t.Fatal("read Home icon enabled Mark as Read")
	}
	rt.app.Key("escape")
	rt.app.Settle()
	dm := id.RoomID("!dm:example.org")
	rt.st.WithLock(func(st *state.Store) {
		st.Rooms["!lobby:example.org"].UnreadMessages = 1
		st.Rooms[dm] = &state.Room{ID: dm, Name: "Friend", DMUserID: "@friend:example.org", UnreadMessages: 1}
		st.RebuildSpacesLocked()
	})
	rt.a.NotifyStateChanged()
	rt.app.Settle()

	calls := make(chan id.RoomID, 2)
	serviceFor(rt.a).MarkSpaceReadFn = func(_ context.Context, spaceID id.RoomID) (mxmodel.SpaceReadResult, error) {
		calls <- spaceID
		return mxmodel.SpaceReadResult{MarkedRooms: 1}, nil
	}
	for _, tc := range []struct {
		label string
		space id.RoomID
	}{
		{"Home", state.SpaceIDHome},
		{"Direct Messages", state.SpaceIDDMs},
	} {
		rt.app.RightClick("label:" + tc.label)
		rt.app.Settle()
		if rt.app.Find("label:Mark as Read").Props.Disabled {
			t.Fatalf("%s icon disabled Mark as Read", tc.label)
		}
		rt.app.Press("label:Mark as Read")
		rt.app.Settle()
		waitUntil(t, rt.app, tc.label+" mark as read", func() bool { return len(calls) == 1 })
		if got := <-calls; got != tc.space {
			t.Fatalf("%s marked %s, want %s", tc.label, got, tc.space)
		}
		waitUntil(t, rt.app, tc.label+" action finished", func() bool {
			return !rt.app.Exists("id:space-read-progress")
		})
	}
}

func TestSpaceRailMarkAsReadPartialFailure(t *testing.T) {
	t.Parallel()
	rt := newRailTest(t, 1)
	alpha := id.RoomID("!alpha:example.org")
	setSpaceRoomUnread(rt, alpha, true)
	rt.app.Settle()
	serviceFor(rt.a).MarkSpaceReadFn = func(context.Context, id.RoomID) (mxmodel.SpaceReadResult, error) {
		return mxmodel.SpaceReadResult{MarkedRooms: 2, FailedRooms: 1}, nil
	}
	rt.app.RightClick("label:Alpha")
	rt.app.Settle()
	rt.app.Press("label:Mark as Read")
	waitUntil(t, rt.app, "partial failure toast", func() bool {
		return rt.app.Exists("text:Could not mark 1 room as read")
	})
}
