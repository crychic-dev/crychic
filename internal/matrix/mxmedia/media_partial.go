// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

import (
	"errors"
)

// ErrDownloadPaused is the cause to cancel an attachment download's context
// with to keep the bytes it has received, so the next download of the same
// attachment resumes from there. Any other cancellation drops them.
var ErrDownloadPaused = errors.New("download paused")
