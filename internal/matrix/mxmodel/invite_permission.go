// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"crychic/internal/msc"

	"errors"
	"net/http"

	"maunium.net/go/mautrix"
)

var (
	// MInviteBlocked matches the Matrix v1.18 (MSC4380) error returned when
	// inviting a user who blocks room invites.
	MInviteBlocked = mautrix.RespError{
		ErrCode:    msc.InviteBlocked.ReadForm(),
		StatusCode: http.StatusForbidden,
	}
)

// IsInviteBlockedError reports whether err is a Matrix M_INVITE_BLOCKED error
// (or the mapped ErrInviteBlocked sentinel).
func IsInviteBlockedError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrInviteBlocked) || errors.Is(err, MInviteBlocked) {
		return true
	}
	var respErr mautrix.RespError
	if errors.As(err, &respErr) && respErr.ErrCode == MInviteBlocked.ErrCode {
		return true
	}
	var respErrPtr *mautrix.RespError
	if errors.As(err, &respErrPtr) && respErrPtr != nil && respErrPtr.ErrCode == MInviteBlocked.ErrCode {
		return true
	}
	var httpErr mautrix.HTTPError
	if errors.As(err, &httpErr) && httpErr.RespError != nil && httpErr.RespError.ErrCode == MInviteBlocked.ErrCode {
		return true
	}
	return false
}
