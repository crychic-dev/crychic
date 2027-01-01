// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"
)

func TestHistoryPreviewAllowed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		worldReadable, known, want bool
	}{
		{true, true, true},
		{false, true, false},
		{false, false, true},
	} {
		if got := HistoryPreviewAllowed(tc.worldReadable, tc.known); got != tc.want {
			t.Errorf("HistoryPreviewAllowed(%v, %v) = %v", tc.worldReadable, tc.known, got)
		}
	}
}
