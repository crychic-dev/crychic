// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package callstats

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"
	"crychic/internal/state"
)

// HealthText says why a member's audio does not reach this device,
// or "" when it does.
func HealthText(cx *core.Scope, h state.CallReceiveHealth) string {
	switch h {
	case state.CallReceiveNoTrack:
		return locales.CallReceiveNoTrack(cx)
	case state.CallReceiveNoPackets:
		return locales.CallReceiveNoPackets(cx)
	case state.CallReceiveNoKey:
		return locales.CallReceiveNoKey(cx)
	case state.CallReceiveDecryptFailing:
		return locales.CallReceiveDecryptFailing(cx)
	}
	return ""
}
