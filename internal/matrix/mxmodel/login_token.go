// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"time"
)

var (
	// ErrLoginTokenUnavailable means the server does not let this account
	// create login tokens.
	ErrLoginTokenUnavailable = errors.New("this account cannot create login codes")
	// ErrLoginTokenRateLimited means the server refused another login token
	// so soon after the last one.
	ErrLoginTokenRateLimited = errors.New("too many login codes requested, try again later")
	// ErrLoginTokenUnsupported means the homeserver does not offer logging in
	// with a token created on another device.
	ErrLoginTokenUnsupported = errors.New("this homeserver does not support login codes")
	// ErrLoginTokenEmpty means no login token was entered.
	ErrLoginTokenEmpty = errors.New("enter a login code")
	// ErrLoginTokenInvalid means the server refused the token: it was
	// mistyped, already used, or expired.
	ErrLoginTokenInvalid = errors.New("the login code is wrong, used, or expired")
)

// LoginToken is a single-use m.login.token that signs another device in to
// this account until ExpiresAt.
type LoginToken struct {
	Token     string
	ExpiresAt time.Time
}

// Remaining returns how long the token is still accepted at now, never
// less than zero.
func (t LoginToken) Remaining(now time.Time) time.Duration {
	return max(t.ExpiresAt.Sub(now), 0)
}

// Expired reports whether the server no longer accepts the token at now.
func (t LoginToken) Expired(now time.Time) bool {
	return t.Token == "" || !now.Before(t.ExpiresAt)
}
