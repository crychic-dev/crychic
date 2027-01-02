// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package accountreg

import (
	"regexp"
	"strings"
	"testing"
)

func TestAccountID(t *testing.T) {
	format := regexp.MustCompile("^[0-9a-f]{32}$")
	seen := map[string]bool{}
	for range 100 {
		id, err := NewID()
		if err != nil || !format.MatchString(id) || seen[id] {
			t.Fatalf("generated ID %q, error %v", id, err)
		}
		seen[id] = true
	}
	for _, id := range []string{"a", "z0_9-", strings.Repeat("a", 64)} {
		if !ValidID(id) {
			t.Errorf("rejected %q", id)
		}
	}
	for _, id := range []string{"", "..", "a/b", "A", "ä", strings.Repeat("a", 65)} {
		if ValidID(id) {
			t.Errorf("accepted %q", id)
		}
	}
}
