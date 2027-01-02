// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
)

func TestMobileBackgroundMemoryPressureKeepsRoomLive(t *testing.T) {
	t.Parallel()
	const rid = id.RoomID("!lobby:example.org")
	env := mobileTestEnv()
	env.Lifecycle = core.LifecycleActive
	messages := openTestMessages(rid, 2)
	messages[1].Body = "Back at four"
	a, st, app := newMobileBackTestApp(t, env, func(s *state.Store) {
		s.Account.UserID = "@alice:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Lobby"}
		s.UpsertMessageLocked(rid, messages[0])
	})
	a.selectRoom(rid)
	app.Settle()
	app.Find("id:chat-timeline-scroll >> text:hi")

	env.Lifecycle = core.LifecycleBackground
	app.SetEnvironment(env)
	for _, level := range []core.MemoryPressure{core.MemoryPressureWarning, core.MemoryPressureCritical} {
		picture := &mxmedia.Image{SVG: []byte(testVectorSVG)}
		if a.mediaState.vectors.parse(picture) == nil {
			t.Fatal("failed to cache the test picture")
		}
		app.SimulateMemoryPressure(level)
		if a.mediaState.vectors.ready(picture) {
			t.Fatalf("memory pressure %v kept the cached picture", level)
		}
	}
	st.WithLock(func(s *state.Store) { s.UpsertMessageLocked(rid, messages[1]) })
	a.NotifyStateChanged()
	env.Lifecycle = core.LifecycleActive
	app.SetEnvironment(env)
	app.Settle()
	if a.selectedRoom.Get() != rid {
		t.Fatal("resuming lost the open room")
	}
	app.Find("id:chat-timeline-scroll >> text:hi")
	app.Find("id:chat-timeline-scroll >> text:Back at four")
}
