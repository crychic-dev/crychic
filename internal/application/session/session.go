// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package session binds application tasks to a single sign-in.
package session

import (
	"context"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/application/account"
	"pingwink/internal/application/composer"
)

type Session struct {
	user          id.UserID
	ctx           context.Context
	cancel        context.CancelFunc
	drafts        *composer.Drafts
	profile       *account.Profile
	cancelProfile context.CancelFunc
}

func New(parent context.Context, user id.UserID) *Session {
	ctx, cancel := context.WithCancel(parent)
	return &Session{user: user, ctx: ctx, cancel: cancel, drafts: composer.NewDrafts(ctx)}
}

func (s *Session) Account() id.UserID       { return s.user }
func (s *Session) Context() context.Context { return s.ctx }
func (s *Session) Drafts() *composer.Drafts { return s.drafts }

// OpenProfile seeds a new form only on the first visit in this settings session.
func (s *Session) OpenProfile(initial account.ProfileValues) *account.Profile {
	if s.ctx.Err() != nil {
		return nil
	}
	if s.profile == nil {
		ctx, cancel := context.WithCancel(s.ctx)
		s.profile = account.NewProfile(ctx, initial)
		s.cancelProfile = cancel
	}
	return s.profile
}

func (s *Session) CloseProfile() {
	if s.cancelProfile != nil {
		s.cancelProfile()
		s.cancelProfile = nil
		s.profile = nil
	}
}

func (s *Session) Close() {
	s.cancel()
	s.CloseProfile()
	s.drafts.Close()
}
