// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"maunium.net/go/mautrix"

	"pingwink/internal/state"
)

func TestProfileWriteAuthority(t *testing.T) {
	var requests atomic.Int32
	s, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "unexpected profile operation", http.StatusForbidden)
	}, &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}})
	s.publishAccount(func(st *state.Store) { st.Account.Verified = true })
	a := s.CurrentSignIn()
	ctx := t.Context()
	if a.SaveTimeZone(ctx, "UTC") == nil || a.SaveDisplayName(ctx, "Before") == nil {
		t.Fatal("ignored field permissions")
	}
	s.serverCaps.CanSetDisplayName, s.serverCaps.CanSetTimeZone = true, true
	if !errors.Is(a.SaveTimeZone(ctx, "Mars/Garden"), ErrInvalidTimeZone) {
		t.Fatal("accepted invalid zone")
	}
	st.WithLock(func(s *state.Store) { s.Account.Verified = false })
	if a.SavePresenceMessage(ctx, "status") == nil || a.SaveDisplayName(ctx, "Before") == nil {
		t.Fatal("ignored verification loss")
	}
	s.endSignIn(false)
	s.publishAccount(func(st *state.Store) { st.Account.Verified = true })
	if s.CurrentSignIn() == a || a.SavePresenceMessage(ctx, "status") == nil || a.SaveTimeZone(ctx, "") == nil || a.SaveDisplayName(ctx, "Old") == nil {
		t.Fatal("borrowed a new sign-in")
	}
	if requests.Load() != 0 {
		t.Fatal("unauthorized network operation")
	}
}

func TestProfileRevokedWhileSaving(t *testing.T) {
	for _, tc := range []struct {
		field string
		write func(*SignIn, context.Context, string) error
		value string
	}{
		{"name", (*SignIn).SaveDisplayName, "Alice"},
		{"zone", (*SignIn).SaveTimeZone, "UTC"},
		{"presence", (*SignIn).SavePresenceMessage, "Busy"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			s, st, wait, release := holdAccountRequest(t)
			s.serverCaps.CanSetDisplayName, s.serverCaps.CanSetTimeZone = true, true
			s.publishAccount(func(st *state.Store) { st.Account.Verified = true })
			a := s.CurrentSignIn()
			done := make(chan error, 1)
			go func() { done <- tc.write(a, t.Context(), tc.value) }()
			wait()
			if tc.field == "presence" {
				st.WithLock(func(st *state.Store) { st.Account.Verified = false })
			} else {
				s.mu.Lock()
				s.serverCaps.CanSetDisplayName, s.serverCaps.CanSetTimeZone = false, false
				s.mu.Unlock()
			}
			release()
			if <-done == nil || st.Account.TimeZone != "" || st.Account.DisplayName != "" || st.StatusMessages[a.user] != "" {
				t.Fatal("published after losing permission")
			}
		})
	}
}
