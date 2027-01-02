// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package clienterr

import (
	"errors"
)

var ErrInsecureHomeserver = errors.New("server-provided homeserver URL must use HTTPS")
