// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/oauth"

	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

const (
	AccountManagementActionProfile           = oauth.AccountManagementActionProfile
	AccountManagementActionAccountDeactivate = oauth.AccountManagementActionAccountDeactivate
	AccountManagementActionDeviceList        = oauth.AccountManagementActionDeviceList
	AccountManagementActionDeviceDelete      = oauth.AccountManagementActionDeviceDelete
	AccountManagementActionDeviceView        = oauth.AccountManagementActionDeviceView
)

// AccountManagement returns the server's account management page, or nil
// when the server does not support the OAuth 2.0 API.
func (s *Service) AccountManagement(ctx context.Context) (*mxmodel.AccountManagement, error) {
	if s.client == nil || s.client.Client == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return accountManagement(ctx, s.client.Client)
}

func accountManagement(ctx context.Context, cli *mautrix.Client) (*mxmodel.AccountManagement, error) {
	meta, err := cli.OAuthGetServerMetadata(ctx)
	if mxerr.IsEndpointUnsupported(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	} else if meta == nil {
		return nil, nil
	}
	return &mxmodel.AccountManagement{URI: webURLOrEmpty(meta.AccountManagementURI), Actions: meta.AccountManagementActionsSupported}, nil
}
