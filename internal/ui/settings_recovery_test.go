// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"crychic/internal/matrix/uia"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/state"
)

func startSecurityTab(t *testing.T, hasRecoveryKey bool, setup func(a *App)) (*App, *nsgotest.App) {
	t.Helper()
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account = state.AccountState{
			Initialized:         true,
			LoggedIn:            true,
			Verified:            true,
			VerificationChecked: true,
			HasCrossSigning:     true,
			HasSSSS:             hasRecoveryKey,
			UserID:              "@me:example.org",
		}
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	if setup != nil {
		setup(a)
	}
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1024, 720))
	app.Advance(0)
	a.openSettingsTab("privacy")
	app.Advance(0)
	return a, app
}

func shownRecoveryKey(t *testing.T, app *nsgotest.App) string {
	t.Helper()
	for _, text := range app.Texts() {
		if recoveryKeyPattern.MatchString(text) {
			return strings.ReplaceAll(text, "\n", " ")
		}
	}
	t.Fatalf("no recovery key in %v", app.Texts())
	return ""
}

func TestSecurityRecoveryChangesKey(t *testing.T) {
	t.Parallel()
	var (
		mu     sync.Mutex
		stored []string
	)
	a, app := startSecurityTab(t, true, func(a *App) {
		serviceFor(a).RecoveryAPI = &fakeRecovery{canChange: true, change: func(key string) error {
			mu.Lock()
			stored = append(stored, key)
			mu.Unlock()
			return nil
		}, reset: func(string, *uia.Auth) error {
			t.Error("changing the key must not reset encryption")
			return nil
		}}
	})
	app.Press("text:Change Recovery Key")
	app.Settle()
	requireTexts(t, app, "Change Recovery Key?")
	app.Press("id:recovery-begin")
	app.Settle()
	key := shownRecoveryKey(t, app)

	app.Press("id:recovery-continue")
	waitUntil(t, app, "key stored", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(stored) == 1
	})
	app.Settle()
	mu.Lock()
	gotStored := append([]string(nil), stored...)
	mu.Unlock()
	if len(gotStored) != 1 || gotStored[0] != key {
		t.Fatalf("stored keys = %q, want [%q]", gotStored, key)
	}
	if got := a.toastText.Get(); got != "Recovery key changed" {
		t.Fatalf("toast = %q", got)
	}
}

func TestSecurityRecoverySetsUpMissingKey(t *testing.T) {
	t.Parallel()
	calls := 0
	a, app := startSecurityTab(t, false, func(a *App) {
		serviceFor(a).RecoveryAPI = &fakeRecovery{canChange: true, change: func(string) error {
			calls++
			return nil
		}}
	})
	if app.Exists("text:Change Recovery Key") {
		t.Fatal("an account without a recovery key has nothing to change")
	}
	app.Press("text:Set Up Recovery Key")
	app.Settle()
	requireTexts(t, app, "Set Up Encryption")
	app.Press("id:recovery-begin")
	app.Settle()
	app.Press("id:recovery-continue")
	waitUntil(t, app, "key stored", func() bool { return calls == 1 })
	app.Settle()
	if got := a.toastText.Get(); got != "Recovery key set up" {
		t.Fatalf("toast = %q", got)
	}
}

func TestSecurityRecoveryResetsWhenKeysMissing(t *testing.T) {
	t.Parallel()
	var resets []string
	a, app := startSecurityTab(t, true, func(a *App) {
		serviceFor(a).RecoveryAPI = &fakeRecovery{change: func(string) error {
			t.Error("a device without every secret cannot change the key")
			return nil
		}, reset: func(key string, _ *uia.Auth) error {
			resets = append(resets, key)
			return nil
		}}
	})
	app.Press("text:Change Recovery Key")
	app.Settle()
	requireTexts(t, app, "Reset Encryption?",
		"This device does not have all of your encryption keys, so a new recovery key means resetting encryption. Your other devices and contacts will need to verify you again.")
	app.Press("id:recovery-begin")
	app.Settle()
	key := shownRecoveryKey(t, app)
	app.Press("id:recovery-continue")
	waitUntil(t, app, "reset applied", func() bool { return len(resets) == 1 })
	app.Settle()
	if got := resets[0]; got != key {
		t.Fatalf("reset key = %q, shown %q", got, key)
	}
	if got := a.toastText.Get(); got != "Encryption reset" {
		t.Fatalf("toast = %q", got)
	}
}

func TestSecurityRecoveryResetCancel(t *testing.T) {
	t.Parallel()
	_, app := startSecurityTab(t, true, func(a *App) {
		serviceFor(a).RecoveryAPI = &fakeRecovery{reset: func(string, *uia.Auth) error {
			t.Error("cancelled reset ran")
			return nil
		}}
	})
	app.Press("text:Reset Encryption")
	app.Settle()
	requireTexts(t, app, "Reset Encryption?")
	app.Press("text:Cancel")
	app.Settle()
	if app.Exists("text:Reset Encryption?") {
		t.Fatal("dialog still open after Cancel")
	}
}

func TestRecoveryPanelDiscardsKeyOnCancel(t *testing.T) {
	t.Parallel()
	fake := &fakeRecovery{}
	_, app := startSecurityTab(t, true, func(a *App) { serviceFor(a).RecoveryAPI = fake })
	app.Press("text:Reset Encryption")
	app.Settle()
	app.Press("id:recovery-begin")
	app.Settle()
	key := shownRecoveryKey(t, app)
	app.Press("text:Cancel")
	app.Settle()
	if !slices.Contains(fake.discarded, key) {
		t.Fatalf("discarded = %q, want the abandoned key %q", fake.discarded, key)
	}
}
