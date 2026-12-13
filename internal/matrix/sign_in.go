// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"database/sql"

	"go.mau.fi/gomuks/pkg/hicli"
	"golang.org/x/sync/singleflight"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// SignIn identifies one authenticated generation. Ordinary sync and verification
// updates retain it, even if the synchronized room cache was rebuilt.
type SignIn struct {
	service   *Service
	client    *mautrix.Client
	hi        *hicli.HiClient
	db        *sql.DB
	media     *MediaManager
	user      id.UserID
	device    id.DeviceID
	ctx       context.Context
	cancel    context.CancelFunc
	portraits singleflight.Group
	receipts  map[receiptKey]*readingReceipt // guarded by service.mu
}

func (a *SignIn) UserID() id.UserID        { return a.user }
func (a *SignIn) Context() context.Context { return a.ctx }

// CurrentSignIn returns nil from the start of logout, not just after the wipe.
func (s *Service) CurrentSignIn() *SignIn {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loggingOut.Load() || s.stopped {
		return nil
	}
	return s.signIn
}

// publishAccount updates the lifetime in the same transaction as its identity.
// Canceling may wake arbitrary work, so do that only after releasing both locks.
func (s *Service) publishAccount(update func(*state.Store)) {
	var old *SignIn
	s.store.WithLock(func(st *state.Store) {
		update(st)
		s.mu.Lock()
		defer s.mu.Unlock()
		acc := &st.Account
		active := acc.LoggedIn && acc.UserID != "" && !s.loggingOut.Load() && !s.stopped &&
			s.client != nil && s.client.Client != nil && s.client.Client.UserID == acc.UserID
		if a := s.signIn; active && a != nil && a.hi == s.client && a.client == s.client.Client && a.media == s.media &&
			a.user == acc.UserID && a.device == acc.DeviceID {
			return
		}
		old, s.signIn = s.signIn, nil
		if old != nil {
			st.ClearDiscoveryLocked()
		}
		if active {
			ctx, cancel := context.WithCancel(context.Background())
			s.signIn = &SignIn{service: s, hi: s.client, db: s.sqlDB, client: s.client.Client, media: s.media,
				user: acc.UserID, device: acc.DeviceID, ctx: ctx, cancel: cancel}
		}
	})
	if old != nil {
		old.cancel()
	}
}

func (s *Service) endSignIn(stopping bool) {
	s.mu.Lock()
	s.stopped = s.stopped || stopping
	old := s.signIn
	s.signIn = nil
	s.mu.Unlock()
	if old != nil {
		old.cancel()
	}
}

func (a *SignIn) Current() bool {
	return a != nil && a.ctx.Err() == nil && a.service.CurrentSignIn() == a
}

func avatarRef(uri id.ContentURIString, size int) MediaRef {
	return MediaRef{MXC: uri, Size: size, Use: MediaAvatar}
}

// PeekAvatar and FetchAvatar never resolve the application's next media manager.
func (a *SignIn) PeekAvatar(uri id.ContentURIString, size int) *MediaImage {
	if uri == "" || size <= 0 || !a.Current() || a.media == nil {
		return nil
	}
	picture := a.media.Peek(avatarRef(uri, size))
	if !a.Current() {
		return nil
	}
	return picture
}

func (a *SignIn) FetchAvatar(ctx context.Context, uri id.ContentURIString, size int) (*MediaImage, error) {
	if !a.Current() {
		return nil, ErrNotLoggedIn
	}
	if uri == "" || size <= 0 || a.media == nil {
		return nil, errNoMedia
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	picture, err := a.media.fetch(ctx, avatarRef(uri, size).request(), a)
	if !a.Current() {
		return nil, ErrNotLoggedIn
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return picture, err
}
