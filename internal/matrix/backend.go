// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"

	"crychic/internal/backend"
	"crychic/internal/matrix/mxmodel"
)

// serviceBackend is a Service as the interface sees it. It is comparable, and
// two of one Service are equal.
type serviceBackend struct{ *Service }

var _ backend.Service = serviceBackend{}

// Backend returns s for the interface, or nil when s is nil.
func (s *Service) Backend() backend.Service {
	if s == nil {
		return nil
	}
	return serviceBackend{s}
}

func (b serviceBackend) Calls() backend.Calls         { return b.Service.Calls() }
func (b serviceBackend) Conn() backend.Connection     { return b.Service.Conn() }
func (b serviceBackend) Identity() backend.Identity   { return b.Service.Identity() }
func (b serviceBackend) Presence() backend.Presence   { return b.Service.Presence() }
func (b serviceBackend) RoomState() backend.RoomState { return b.Service.RoomState() }
func (b serviceBackend) Trust() backend.Trust         { return b.Service.Trust() }

func (b serviceBackend) Media() backend.Media {
	if m := b.Service.Media(); m != nil {
		return m
	}
	return nil
}

// Backend returns s for the interface: the same value on every call, or nil
// when s is nil.
func (s *AccountSession) Backend() *backend.Session {
	if s == nil {
		return nil
	}
	s.backendOnce.Do(func() {
		s.backend = &backend.Session{ID: s.ID, Store: s.Store, Prefs: s.Prefs, Service: s.Service.Backend()}
		if s.Cache != nil {
			s.backend.Cache = s.Cache
		}
	})
	return s.backend
}

// accountsBackend is an AccountManager as the interface sees it.
type accountsBackend struct{ *AccountManager }

var _ backend.Accounts = accountsBackend{}

// Backend returns m for the interface, or nil when m is nil.
func (m *AccountManager) Backend() backend.Accounts {
	if m == nil {
		return nil
	}
	return accountsBackend{m}
}

func (b accountsBackend) ActiveSession() *backend.Session {
	return b.AccountManager.ActiveSession().Backend()
}

func (b accountsBackend) PendingSession() *backend.Session {
	return b.AccountManager.PendingSession().Backend()
}

func (b accountsBackend) Session(accountID string) *backend.Session {
	return b.AccountManager.Session(accountID).Backend()
}

func (b accountsBackend) Sessions() []*backend.Session {
	sessions := b.AccountManager.Sessions()
	out := make([]*backend.Session, len(sessions))
	for i, s := range sessions {
		out[i] = s.Backend()
	}
	return out
}

func (b accountsBackend) SwitchAccount(accountID string) (*backend.Session, error) {
	s, err := b.AccountManager.SwitchAccount(accountID)
	return s.Backend(), err
}

func (b accountsBackend) BeginAddAccount(ctx context.Context) (*backend.Session, error) {
	s, err := b.AccountManager.BeginAddAccount(ctx)
	return s.Backend(), err
}

func (b accountsBackend) EnsureLoginSession(ctx context.Context) (*backend.Session, error) {
	s, err := b.AccountManager.EnsureLoginSession(ctx)
	return s.Backend(), err
}

func (b accountsBackend) CancelPendingSession(ctx context.Context, pending *backend.Session) error {
	s := b.AccountManager.PendingSession()
	if s.Backend() != pending {
		return nil
	}
	return b.AccountManager.CancelPendingSession(ctx, s)
}

func (b accountsBackend) CommitPendingSession(pending *backend.Session) (*backend.Session, error) {
	s := b.AccountManager.PendingSession()
	if pending == nil || s.Backend() != pending {
		return nil, mxmodel.ErrPendingAccountNotReady
	}
	s, err := b.AccountManager.CommitPendingSession(s)
	return s.Backend(), err
}
