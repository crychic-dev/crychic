// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"
	"time"
)

func TestSupportAllowsDelay(t *testing.T) {
	t.Parallel()
	limited := DelayedSupport{API: DelayedStable, MaxDelay: time.Hour, MaxScheduled: 1}
	legacy := DelayedSupport{API: DelayedLegacy}
	tests := []struct {
		name  string
		s     DelayedSupport
		delay time.Duration
		want  bool
	}{
		{"unsupported", DelayedSupport{}, time.Minute, false},
		{"within limit", limited, time.Hour, true},
		{"over limit", limited, time.Hour + time.Millisecond, false},
		{"zero delay", limited, 0, false},
		{"negative delay", limited, -time.Minute, false},
		{"legacy has no known limit", legacy, 30 * 24 * time.Hour, true},
	}
	for _, tt := range tests {
		if got := tt.s.AllowsDelay(tt.delay); got != tt.want {
			t.Errorf("%s: AllowsDelay(%v) = %v, want %v", tt.name, tt.delay, got, tt.want)
		}
	}
}
