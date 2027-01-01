// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"crychic/internal/state"
)

func (a *App) stopSharing() {
	a.presentation.media.StopVideo(a.activeCall.GetUntracked().InstanceID, state.CallStreamScreen)
}
