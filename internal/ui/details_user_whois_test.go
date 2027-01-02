// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
)

func TestUserDetailsAdminSessions(t *testing.T) {
	t.Parallel()
	a, app := newMutualRoomsUITestApp(t, "en-US")
	serviceFor(a).AdminWhoisFn = func(_ context.Context, userID id.UserID) ([]mxmodel.WhoisSession, bool, error) {
		if userID != "@bob:example.org" {
			t.Errorf("userID = %s", userID)
		}
		return []mxmodel.WhoisSession{
			{DeviceID: "BOBPHONE", IP: "203.0.113.7", LastSeen: time.Date(2026, 12, 1, 9, 30, 0, 0, time.Local), UserAgent: "Element"},
		}, true, nil
	}
	openTestUserDetails(a, app, &mxmodel.UserDetails{UserID: "@bob:example.org", DisplayName: "Bob"})
	waitUntil(t, app, "sessions shown", func() bool { return app.Exists("id:user-details-admin-sessions") })
	requireTexts(t, app, "Sessions Seen by Server", "BOBPHONE", "203.0.113.7, Dec 1 9:30 AM, Element")
}

func TestUserDetailsAdminSessionsHidden(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		user  id.UserID
		self  bool
		probe bool
	}{
		"not admin": {user: "@bob:example.org", probe: true},
		"remote":    {user: "@bob:other.example"},
		"self":      {user: "@me:example.org", self: true},
	} {
		t.Run(name, func(t *testing.T) {
			a, app := newMutualRoomsUITestApp(t, "en-US")
			var probes atomic.Int32
			serviceFor(a).AdminWhoisFn = func(context.Context, id.UserID) ([]mxmodel.WhoisSession, bool, error) {
				probes.Add(1)
				return nil, false, nil
			}
			openTestUserDetails(a, app, &mxmodel.UserDetails{UserID: tc.user, DisplayName: "Bob", IsSelf: tc.self})
			requireTexts(t, app, "Bob")
			if tc.probe {
				waitUntil(t, app, "whois probed", func() bool { return probes.Load() > 0 })
			}
			app.Settle()
			if app.Exists("id:user-details-admin-sessions") {
				t.Fatal("the sessions group should be hidden")
			}
			if probed := probes.Load() > 0; probed != tc.probe {
				t.Fatalf("probed = %v, want %v", probed, tc.probe)
			}
		})
	}
}

func TestUserDetailsCloseCancelsWhois(t *testing.T) {
	t.Parallel()
	a, app := newMutualRoomsUITestApp(t, "en-US")
	started := make(chan context.Context, 1)
	release := make(chan struct{})
	defer close(release)
	serviceFor(a).AdminWhoisFn = func(ctx context.Context, _ id.UserID) ([]mxmodel.WhoisSession, bool, error) {
		started <- ctx
		select {
		case <-ctx.Done():
		case <-release:
		}
		return nil, false, ctx.Err()
	}
	openTestUserDetails(a, app, &mxmodel.UserDetails{UserID: "@bob:example.org", DisplayName: "Bob"})
	waitUntil(t, app, "WHOIS request", func() bool { return len(started) > 0 })
	ctx := <-started
	if ctx.Err() != nil {
		t.Fatal("WHOIS cancelled while details were open")
	}
	app.Key("escape")
	app.Advance(time.Second)
	if app.Exists("id:user-details-scroll") {
		t.Fatal("user details did not close")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("WHOIS context after closing details: %v", ctx.Err())
	}
}

func TestUserDetailsWhoisAfterAccountSwitch(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a, _, _, bob, app := newMultiAccountTestApp(t)
		release := make(chan struct{})
		var started bool
		// Each account has its own service.
		fakeAccount := func() {
			f := serviceFor(a)
			f.ModerationAPI = &fakeAccountModeration{}
			f.GetMutualRoomsFn = func(context.Context, id.UserID) (*mxmodel.MutualRoomsResult, error) {
				return &mxmodel.MutualRoomsResult{}, nil
			}
			f.GetUserProfileFn = func(context.Context, id.UserID, id.RoomID) (mxmodel.UserProfile, error) {
				return mxmodel.UserProfile{}, nil
			}
			f.GetUserEncryptionInfoFn = func(context.Context, id.UserID) (*mxmodel.UserEncryptionInfo, error) {
				return &mxmodel.UserEncryptionInfo{}, nil
			}
			f.AdminWhoisFn = func(_ context.Context, user id.UserID) ([]mxmodel.WhoisSession, bool, error) {
				if user == "@bob:example.org" {
					started = true
					select {
					case <-release:
					case <-t.Context().Done():
					}
					return []mxmodel.WhoisSession{{DeviceID: "BOBPHONE"}}, true, nil
				}
				return []mxmodel.WhoisSession{{DeviceID: "ALICEPHONE"}}, true, nil
			}
		}
		fakeAccount()
		openTestUserDetails(a, app, &mxmodel.UserDetails{UserID: "@bob:example.org", DisplayName: "Bob"})
		synctest.Wait()
		if !started {
			t.Fatal("Alice's WHOIS request did not start")
		}
		if !a.switchAccount(bob.ID) {
			t.Fatal("switch to Bob failed")
		}
		fakeAccount()
		app.Settle()
		openTestUserDetails(a, app, &mxmodel.UserDetails{UserID: "@alice:example.org", DisplayName: "Alice"})
		waitUntil(t, app, "Bob's WHOIS result", func() bool { return app.Exists("text:ALICEPHONE") })
		close(release)
		synctest.Wait()
		app.Settle()
		requireTexts(t, app, "ALICEPHONE")
		if app.Exists("text:BOBPHONE") {
			t.Fatal("Alice's WHOIS result appeared in Bob's session")
		}
	})
}
