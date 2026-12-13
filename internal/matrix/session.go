// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"strings"

	"go.mau.fi/gomuks/pkg/hicli"
	"maunium.net/go/mautrix"
)

// mediaSession is the narrow slice of the authenticated Matrix session that
// MediaManager needs: the current homeserver base URL and access token for
// media downloads, and media upload. The token rotates at runtime, so
// Session must query it live rather than snapshot it at construction.
type mediaSession interface {
	Session() (baseURL, token string, ok bool)
	UploadMedia(ctx context.Context, req *mautrix.ReqUploadMedia) (*mautrix.RespMediaUpload, error)
}

// An old media manager must never follow a service into another sign-in.
type hicliSession struct {
	client *hicli.HiClient
}

func (h *hicliSession) Session() (baseURL, token string, ok bool) {
	if h.client == nil || h.client.Client == nil || !h.client.IsLoggedIn() {
		return "", "", false
	}
	cli := h.client.Client
	if cli.HomeserverURL == nil || cli.AccessToken == "" {
		return "", "", false
	}
	return strings.TrimRight(cli.HomeserverURL.String(), "/"), cli.AccessToken, true
}

func (h *hicliSession) UploadMedia(ctx context.Context, req *mautrix.ReqUploadMedia) (*mautrix.RespMediaUpload, error) {
	if h.client == nil || h.client.Client == nil || !h.client.IsLoggedIn() {
		return nil, ErrNotLoggedIn
	}
	return h.client.Client.UploadMedia(ctx, *req)
}
