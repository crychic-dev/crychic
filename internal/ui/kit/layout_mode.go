// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// HeaderBarHeight is the standard height of top bars across rooms,
	// dialogs, settings, threads, invites, and login.
	HeaderBarHeight core.Points = 48
	// HeaderBackInset is the left/top inset of a 32x32 back button inside a
	// 48pt header bar ((48-32)/2 = 8), keeping every back button aligned at
	// the exact same (8, 8) position.
	HeaderBackInset core.Points = 8
)
