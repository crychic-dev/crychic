// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// accountSession pins the destination of an account mutation, including any preparatory upload.
type accountSession struct {
	service    *Service
	client     *mautrix.Client
	media      *MediaManager
	owner      id.UserID
	device     id.DeviceID
	generation uint64
	signIn     *SignIn
	permitted  func(ServerCapabilities) bool
}

func (s *Service) accountForWrite(ctx context.Context) (accountSession, error) {
	if s == nil || s.store == nil {
		return accountSession{}, ErrClientUnavailable
	}
	var account accountSession
	s.store.WithRLock(func(st *state.Store) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stopped || s.loggingOut.Load() || s.client == nil || s.client.Client == nil || !st.Account.LoggedIn || st.Account.UserID == "" || st.Account.UserID != s.client.Client.UserID {
			return
		}
		account = accountSession{
			service: s, client: s.client.Client, media: s.media, owner: st.Account.UserID,
			device: st.Account.DeviceID, generation: s.profileSessionID, signIn: s.signIn,
		}
	})
	if err := ctx.Err(); err != nil {
		return accountSession{}, err
	}
	if account.client == nil {
		return accountSession{}, ErrNotLoggedIn
	}
	return account, nil
}

// checkLocked verifies the sign-in while both the store and service are locked.
func (a accountSession) checkLocked(ctx context.Context, st *state.Store) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s := a.service
	if s.stopped || s.loggingOut.Load() || s.signIn != a.signIn || s.client == nil || s.client.Client != a.client || s.profileSessionID != a.generation ||
		!st.Account.LoggedIn || st.Account.UserID != a.owner || st.Account.DeviceID != a.device {
		return ErrNotLoggedIn
	}
	if a.permitted != nil && (!a.signIn.verifiedLocked(st) || !a.permitted(s.serverCaps)) {
		return ErrClientUnavailable
	}
	return nil
}

func (a accountSession) check(ctx context.Context) error {
	s := a.service
	var err error
	s.store.WithRLock(func(st *state.Store) {
		s.mu.Lock()
		err = a.checkLocked(ctx, st)
		s.mu.Unlock()
	})
	return err
}

// commit applies related cache and account changes together, never across a session boundary.
func (a accountSession) commit(ctx context.Context, apply func(*state.Store)) error {
	s := a.service
	var err error
	s.store.WithLock(func(st *state.Store) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if err = a.checkLocked(ctx, st); err == nil {
			apply(st)
		}
	})
	return err
}
