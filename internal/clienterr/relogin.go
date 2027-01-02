// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package clienterr

import (
	"errors"
)

var (
	// ErrReloginOtherUser means the new token belongs to another account.
	ErrReloginOtherUser = errors.New("signed in as a different account")
	// ErrReloginOtherDevice means the server gave the new token to another
	// device, so the local keys and history would not match it.
	ErrReloginOtherDevice = errors.New("server did not sign in to the existing device")
)
