// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package clienterr

import (
	"errors"
)

// ErrCryptoStoreUnavailable means the crypto store is not initialized.
var ErrCryptoStoreUnavailable = errors.New("encryption store unavailable")
