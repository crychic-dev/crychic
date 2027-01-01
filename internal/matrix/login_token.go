// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"crychic/internal/matrix/uia"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

type reqGetLoginToken struct {
	Auth any `json:"auth,omitempty"`
}

type respGetLoginToken struct {
	LoginToken  string `json:"login_token"`
	ExpiresInMS int64  `json:"expires_in_ms"`
}

// GenerateLoginToken asks the server for a token another device signs in
// with (POST /login/get_token). The server asks for authentication every
// time, so without auth, or when auth is not enough, it returns a
// *uia.RequiredError.
func (s *Service) GenerateLoginToken(ctx context.Context, auth *uia.Auth) (mxmodel.LoginToken, error) {
	if s.client == nil || s.client.Client == nil || s.client.Account == nil {
		return mxmodel.LoginToken{}, mxerr.ErrClientUnavailable
	}
	return generateLoginToken(ctx, s.client.Client, s.client.Account.UserID, auth, time.Now)
}

func generateLoginToken(ctx context.Context, cli *mautrix.Client, userID id.UserID, auth *uia.Auth, now func() time.Time) (mxmodel.LoginToken, error) {
	// The expiry counts from before the request, so a slow answer never
	// makes the token look valid for longer than the server allows.
	start := now()
	var resp respGetLoginToken
	err := uia.Request(ctx, cli, userID, cli.BuildClientURL("v1", "login", "get_token"), auth, func(authData any) any {
		return &reqGetLoginToken{Auth: authData}
	}, &resp)
	if err != nil {
		return mxmodel.LoginToken{}, classifyLoginTokenError(err)
	}
	if resp.LoginToken == "" || resp.ExpiresInMS <= 0 {
		return mxmodel.LoginToken{}, errors.New("server returned an incomplete login token")
	}
	return mxmodel.LoginToken{
		Token:     resp.LoginToken,
		ExpiresAt: start.Add(time.Duration(resp.ExpiresInMS) * time.Millisecond),
	}, nil
}

func classifyLoginTokenError(err error) error {
	var uia *uia.RequiredError
	if errors.As(err, &uia) {
		return err
	}
	if errors.Is(err, mautrix.MLimitExceeded) {
		return mxmodel.ErrLoginTokenRateLimited
	}
	// The spec answers 400 when the user may not create tokens; servers
	// without the endpoint answer 404 or M_UNRECOGNIZED.
	var httpErr mautrix.HTTPError
	if errors.Is(err, mautrix.MForbidden) || mxerr.IsEndpointUnsupported(err) ||
		(errors.As(err, &httpErr) && httpErr.IsStatus(http.StatusBadRequest)) {
		return mxmodel.ErrLoginTokenUnavailable
	}
	return err
}

// LoginWithToken signs in to a new session with a token another device
// created (the m.login.token flow).
func (s *Service) LoginWithToken(ctx context.Context, info *mxmodel.LoginInfo, token string) error {
	if info == nil || !info.SupportsLoginToken {
		return mxmodel.ErrLoginTokenUnsupported
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return mxmodel.ErrLoginTokenEmpty
	}
	target := newSessionTarget{s}
	if err := target.loginToken(s.log.WithContext(ctx), info.HomeserverURL, token); err != nil {
		// The spec answers 403 M_FORBIDDEN for a token it does not accept.
		if errors.Is(err, mautrix.MForbidden) {
			return mxmodel.ErrLoginTokenInvalid
		}
		return err
	}
	target.finish(ctx)
	return nil
}
