// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"crychic/internal/clienterr"
	"errors"
)

var (
	// ErrReloginUnavailable means the account holds no stored session to sign
	// in to again, so a normal sign-in is needed.
	ErrReloginUnavailable = errors.New("no stored session to sign in to again")
)

// Relogin errors exposed to the UI.
var (
	// ErrReloginOtherUser means the new token belongs to another account.
	ErrReloginOtherUser = clienterr.ErrReloginOtherUser
	// ErrReloginOtherDevice means the server opened a different device.
	ErrReloginOtherDevice = clienterr.ErrReloginOtherDevice
)
