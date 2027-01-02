// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"crychic/internal/clienterr"
	"net"
	"net/url"
	"strings"

	"maunium.net/go/mautrix/id"
)

// LoginInfo describes the resolved homeserver and its supported authentication methods.
type LoginInfo struct {
	HomeserverURL         string
	ServerName            string
	PrefillUser           string
	SupportsOAuth         bool
	SupportsOAuthRegister bool
	SupportsSSO           bool
	SupportsPassword      bool
	// SupportsDeviceCode reports whether the user can approve this login from
	// another device with the OAuth 2.0 device authorization grant.
	SupportsDeviceCode bool
	// SupportsRegister reports whether the server accepts /_matrix/client/v3/register
	// account creation.
	SupportsRegister bool
	// SupportsLoginToken reports whether a signed-in device can create a
	// login token for this login: the m.login.token flow says get_login_token.
	SupportsLoginToken bool
}

// SupportsBrowser reports whether the server supports OAuth 2.0 or SSO browser login.
func (l *LoginInfo) SupportsBrowser() bool {
	return l != nil && (l.SupportsOAuth || l.SupportsSSO)
}

// LoginTokenOnly reports whether a code from another device is the only way
// this server offers to log in.
func (l *LoginInfo) LoginTokenOnly() bool {
	return l != nil && l.SupportsLoginToken && !l.SupportsPassword && !l.SupportsBrowser()
}

// SupportsRegistration reports whether the server allows creating a new account
// via OAuth 2.0 (prompt=create) or /_matrix/client/v3/register.
func (l *LoginInfo) SupportsRegistration() bool {
	return l != nil && (l.SupportsOAuthRegister || l.SupportsRegister)
}

func (l *LoginInfo) UserIDHint() id.UserID {
	if l.PrefillUser == "" {
		return ""
	}
	return id.NewUserID(l.PrefillUser, l.ServerName)
}

func NeedsHTTPConfirmation(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	return !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback()
}

// AuthCallbackCopy holds localized copy for the localhost OAuth/SSO callback page.
type AuthCallbackCopy struct {
	Lang          string
	SignedInTitle string
	FailedTitle   string
	Success       string
	Cancelled     func(reason string) string
	StateMismatch string
	MissingCode   string
	MissingToken  string
}

var ErrInsecureHomeserver = clienterr.ErrInsecureHomeserver
