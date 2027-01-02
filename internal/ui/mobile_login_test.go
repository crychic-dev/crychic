// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestMobileLoginAfterSwitchingAppsForCode(t *testing.T) {
	t.Parallel()
	const rid = id.RoomID("!lobby:example.org")
	st := state.NewStore()
	st.WithLock(func(s *state.Store) { s.Account.Initialized = true })
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetStartupPending()
	serviceFor(a).LoginAPI = loginTokenTestFake(mxmodel.LoginInfo{
		HomeserverURL: "https://hs.example.org", ServerName: "hs.example.org", SupportsLoginToken: true,
	}, func(_ context.Context, _ *mxmodel.LoginInfo, code string) error {
		if code != "GOOD" {
			return mxmodel.ErrLoginTokenInvalid
		}
		st.WithLock(func(s *state.Store) {
			s.Account.LoggedIn = true
			s.Account.Verified = true
			s.Account.UserID = "@alice:example.org"
			s.Rooms[rid] = &state.Room{ID: rid, Name: "Lobby", HistoryStart: state.HistoryReached}
			s.Timelines[rid] = openTestMessages(rid, 1)
			s.RebuildSpacesLocked()
		})
		a.NotifyStateChanged()
		return nil
	})
	env := mobileTestEnv()
	env.Lifecycle = core.LifecycleActive
	app := nsgotest.Start(t, a.Root, nsgotest.Size(320, 568), nsgotest.Environment(env))
	app.Post(a.SetStartupReady)
	app.Settle()
	advanceToLoginStep2(t, app, "matrix.org", "Log in to hs.example.org")
	env.Lifecycle = core.LifecycleBackground
	app.SetEnvironment(env)
	app.Settle()
	env.Lifecycle = core.LifecycleActive
	app.SetEnvironment(env)
	app.Type("id:login-token-entry >> role:textbox", "GOOD")
	app.Press("id:login-token-submit")
	waitUntil(t, app, "signed-in room list", func() bool { return app.Exists("text:Lobby") })
	app.Press("text:Lobby")
	app.Settle()
	app.Find("id:chat-timeline-scroll >> text:hi")
}
