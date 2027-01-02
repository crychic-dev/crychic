// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"sync"
	"testing"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
)

type fakeAccountModeration struct {
	mu      sync.Mutex
	allowed bool
	status  mxmodel.AccountModeration
	gets    []id.UserID
	sets    []string
}

func (f *fakeAccountModeration) GetAccountModeration(_ context.Context, userID id.UserID) (mxmodel.AccountModeration, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets = append(f.gets, userID)
	return f.status, f.allowed, nil
}

func (f *fakeAccountModeration) SetAccountLocked(_ context.Context, userID id.UserID, locked bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status.Locked = locked
	f.sets = append(f.sets, "lock "+string(userID))
	return nil
}

func (f *fakeAccountModeration) SetAccountSuspended(_ context.Context, userID id.UserID, suspended bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status.Suspended = suspended
	f.sets = append(f.sets, "suspend "+string(userID))
	return nil
}

func TestUserDetailsAccountModeration(t *testing.T) {
	t.Parallel()
	a, app := newMutualRoomsUITestApp(t, "en-US")
	fake := &fakeAccountModeration{allowed: true, status: mxmodel.AccountModeration{Suspended: true}}
	serviceFor(a).ModerationAPI = fake
	openTestUserDetails(a, app, &mxmodel.UserDetails{UserID: "@bob:example.org", DisplayName: "Bob"})
	waitUntil(t, app, "admin group shown", func() bool { return app.Exists("id:user-details-lock-account") })
	requireTexts(t, app, "Server Administration")

	app.Press("id:user-details-lock-account >> role:switch")
	waitUntil(t, app, "locked", func() bool { return a.toastText.GetUntracked() == "Account locked" })
	app.Press("id:user-details-suspend-account >> role:switch")
	waitUntil(t, app, "unsuspended", func() bool { return a.toastText.GetUntracked() == "Account no longer suspended" })

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if !fake.status.Locked || fake.status.Suspended {
		t.Fatalf("status = %+v", fake.status)
	}
	if len(fake.sets) != 2 || fake.sets[0] != "lock @bob:example.org" || fake.sets[1] != "suspend @bob:example.org" {
		t.Fatalf("sets = %v", fake.sets)
	}
}

func TestUserDetailsAccountModerationHidden(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		user    id.UserID
		self    bool
		allowed bool
		probe   bool
	}{
		"not admin": {user: "@bob:example.org", allowed: false, probe: true},
		"remote":    {user: "@bob:other.example", allowed: true},
		"self":      {user: "@me:example.org", self: true, allowed: true},
	} {
		t.Run(name, func(t *testing.T) {
			a, app := newMutualRoomsUITestApp(t, "en-US")
			fake := &fakeAccountModeration{allowed: tc.allowed}
			serviceFor(a).ModerationAPI = fake
			openTestUserDetails(a, app, &mxmodel.UserDetails{UserID: tc.user, DisplayName: "Bob", IsSelf: tc.self})
			requireTexts(t, app, "Bob")
			if tc.probe {
				waitUntil(t, app, "moderation probed", func() bool {
					fake.mu.Lock()
					defer fake.mu.Unlock()
					return len(fake.gets) > 0
				})
			}
			app.Settle()
			if app.Exists("id:user-details-lock-account") {
				t.Fatal("the server administration group should be hidden")
			}
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if probed := len(fake.gets) > 0; probed != tc.probe {
				t.Fatalf("probed = %v, want %v", probed, tc.probe)
			}
		})
	}
}
