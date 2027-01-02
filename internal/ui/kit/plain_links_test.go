// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"testing"
)

func TestSafeExternalURLSchemes(t *testing.T) {
	t.Parallel()
	for _, u := range []string{
		"https://example.org", "http://example.org", "ftp://example.org/f",
		"mailto:a@example.org", "magnet:?xt=urn:btih:abc", " HTTPS://example.org ",
	} {
		if !SafeExternalURL(u) {
			t.Errorf("isSafeExternalURL(%q) = false, want true", u)
		}
	}
	for _, u := range []string{"javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", "example.org", ""} {
		if SafeExternalURL(u) {
			t.Errorf("isSafeExternalURL(%q) = true, want false", u)
		}
	}
}
