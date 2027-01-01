// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
)

// Errors of setting a room's policy server that the UI localizes.
var (
	// ErrPolicyServerName is a server name that is not valid.
	ErrPolicyServerName = errors.New("not a valid server name")
	// ErrPolicyServerNoKey is a server that publishes no usable signing key.
	ErrPolicyServerNoKey = errors.New("the server publishes no policy server key")
)
