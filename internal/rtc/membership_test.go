// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"context"

	"crychic/internal/backend"
)

// unannounced is a place in a call that others do not see yet, where a change
// of the video intent has nothing to update.
type unannounced struct{ backend.CallMembership }

func (unannounced) SetVideoIntent(context.Context, bool) error { return nil }
