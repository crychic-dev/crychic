// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package localsecurity

import (
	"errors"
)

var (
	ErrDatabaseEncryptionUnavailable = errors.New("db encryption requires secure storage")
	ErrDatabaseEncryptionSpace       = errors.New("insufficient space for db copy")
)
