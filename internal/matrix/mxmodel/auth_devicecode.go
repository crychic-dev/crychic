// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
)

var (
	ErrDeviceCodeExpired = errors.New("the code expired")
	ErrDeviceCodeDenied  = errors.New("the login was declined")
)

// DeviceCode is what the user needs to approve a login from another device.
type DeviceCode struct {
	UserCode        string
	VerificationURI string
	// ApprovalURL opens the approval page with the code already filled in when
	// the server offers such a link, and the plain verification page otherwise.
	ApprovalURL string
}
