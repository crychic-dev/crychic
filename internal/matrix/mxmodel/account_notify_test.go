// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"
)

func TestValidNotifyKeyword(t *testing.T) {
	t.Parallel()
	for kw, want := range map[string]bool{"crychic": true, "": false, "a/b": false, "a\\b": false} {
		if got := ValidNotifyKeyword(kw); got != want {
			t.Errorf("ValidNotifyKeyword(%q) = %v, want %v", kw, got, want)
		}
	}
}
