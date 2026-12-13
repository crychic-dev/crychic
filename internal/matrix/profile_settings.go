// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"strings"

	"maunium.net/go/mautrix"
)

// A delayed settings worker must not borrow a replacement sign-in's client.
// Carry the field permission with the session to recheck it at commit too.
func (a *SignIn) profileWrite(ctx context.Context, permitted func(ServerCapabilities) bool) (accountSession, error) {
	account, err := a.service.accountForWrite(ctx)
	if err != nil {
		return accountSession{}, err
	}
	if account.signIn != a {
		return accountSession{}, ErrNotLoggedIn
	}
	account.permitted = permitted
	return account, nil
}

func (a *SignIn) SaveDisplayName(ctx context.Context, name string) error {
	account, err := a.profileWrite(ctx, func(c ServerCapabilities) bool { return c.CanSetDisplayName })
	if err != nil {
		return err
	}
	return account.setDisplayName(mautrix.WithMaxRetries(ctx, 0), name)
}

func (a *SignIn) SaveTimeZone(ctx context.Context, zone string) error {
	account, err := a.profileWrite(ctx, func(c ServerCapabilities) bool { return c.CanSetTimeZone })
	if err != nil {
		return err
	}
	return account.setTimeZone(mautrix.WithMaxRetries(ctx, 0), zone)
}

func (a *SignIn) SavePresenceMessage(ctx context.Context, text string) error {
	account, err := a.profileWrite(ctx, func(ServerCapabilities) bool { return true })
	if err != nil {
		return err
	}
	msg := strings.TrimSpace(text)
	return account.publishPresence(mautrix.WithMaxRetries(ctx, 0), &msg)
}
