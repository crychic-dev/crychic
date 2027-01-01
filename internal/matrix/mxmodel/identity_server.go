// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"net/url"
	"strings"
)

var (
	ErrIdentityServerNotConfigured = errors.New("no identity server is configured")
	ErrIdentityServerInvalidURL    = errors.New("enter a valid identity server address")
	ErrIdentityServerUnavailable   = errors.New("server is not a compatible identity server")
)

type IdentityPolicy struct{ ID, Version, Name, URL string }

type IdentityTermsRequiredError struct {
	ServerURL string
	Policies  []IdentityPolicy
}

func (e *IdentityTermsRequiredError) Error() string { return "identity server terms must be accepted" }

func NormalizeIdentityServerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "?#") {
		return "", ErrIdentityServerInvalidURL
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return "", ErrIdentityServerInvalidURL
	}
	u.Host = strings.ToLower(u.Host)
	return strings.TrimRight(u.String(), "/"), nil
}
