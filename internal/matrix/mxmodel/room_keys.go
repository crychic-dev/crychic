// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
)

var (
	ErrNoRoomKeys        = errors.New("there are no room keys to export")
	ErrKeyFileInvalid    = errors.New("not a valid key file")
	ErrKeyFilePassphrase = errors.New("wrong passphrase or damaged key file")
)
