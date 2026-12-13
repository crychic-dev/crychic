// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package typography

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestLogicalRoles(t *testing.T) {
	for _, tc := range []struct {
		role   Role
		size   core.Points
		weight core.FontWeight
	}{
		{Caption, 12, 0}, {Body, 15, 0}, {Heading, 16, core.FontWeightSemibold}, {Title, 21, core.FontWeightBold},
	} {
		s := tc.role.Style()
		if s.FontSize != tc.size || s.FontWeight != tc.weight || s.FontFamily != "" {
			t.Errorf("role %v: %v/%v/%q", tc.role, s.FontSize, s.FontWeight, s.FontFamily)
		}
	}
}
