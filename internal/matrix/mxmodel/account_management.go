// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"net/url"
	"slices"

	"maunium.net/go/mautrix/id"
	"maunium.net/go/mautrix/oauth"
)

// AccountManagementAction identifies an action on an OAuth 2.0 account
// management page (MSC4191).
type AccountManagementAction = oauth.AccountManagementAction

// AccountManagement is the OAuth 2.0 account management page of a homeserver
// (MSC4191). Servers that support the OAuth 2.0 API manage the account there,
// such as signing devices out, changing the password or deactivating the
// account, because clients must not do it through the client-server API.
type AccountManagement struct {
	// URI is empty when the server supports OAuth 2.0 but names no page.
	URI     string
	Actions []AccountManagementAction
}

// Supports reports whether the account management page takes action.
func (m *AccountManagement) Supports(action oauth.AccountManagementAction) bool {
	return m != nil && slices.Contains(m.Actions, action)
}

// URL returns the page that carries out action with params, or the page
// itself when the server does not support action or action is empty. It
// returns "" when the server names no page.
func (m *AccountManagement) URL(action oauth.AccountManagementAction, params url.Values) string {
	if m == nil || m.URI == "" {
		return ""
	}
	u, err := url.Parse(m.URI)
	if err != nil {
		return ""
	}
	if action == "" || !m.Supports(action) {
		return u.String()
	}
	q := u.Query()
	q.Set("action", string(action))
	for k, vs := range params {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// DeviceURL returns the page that signs out deviceID, or the device list
// when deviceID is empty. It returns "" when the server names no page.
func (m *AccountManagement) DeviceURL(deviceID id.DeviceID) string {
	if deviceID == "" {
		return m.URL(oauth.AccountManagementActionDeviceList, nil)
	}
	params := url.Values{"device_id": {string(deviceID)}}
	if m.Supports(oauth.AccountManagementActionDeviceDelete) {
		return m.URL(oauth.AccountManagementActionDeviceDelete, params)
	}
	return m.URL(oauth.AccountManagementActionDeviceView, params)
}

const (
	AccountManagementActionProfile           = oauth.AccountManagementActionProfile
	AccountManagementActionAccountDeactivate = oauth.AccountManagementActionAccountDeactivate
)
