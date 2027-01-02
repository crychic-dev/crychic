// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"errors"
	"fmt"

	"crychic/internal/matrix/mxmodel"
)

// Sentinel errors for common client-side failures that the UI localizes.
var (
	ErrServiceStopped = errors.New("account service stopped")
)

func classifyGuestError(err error) error {
	if mxmodel.IsGuestAccessForbidden(err) {
		return fmt.Errorf("%w: %w", mxmodel.ErrGuestAccessForbidden, err)
	}
	return err
}
