// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import "testing"

func TestCompleteLinkURL(t *testing.T) {
	t.Parallel()
	cases := []struct{ in, want string }{
		{"example.org", "https://example.org"},
		{" www.example.org/docs?q=1#top ", "https://www.example.org/docs?q=1#top"},
		{"example.org:8448/path", "https://example.org:8448/path"},
		{"//example.org/a", "https://example.org/a"},
		{"bücher.de", "https://bücher.de"},
		{"matrix.to/#/@bob:example.org", "https://matrix.to/#/@bob:example.org"},
		// Already complete, or not a site: left as written.
		{"https://example.org", "https://example.org"},
		{"http://example.org", "http://example.org"},
		{"mailto:a@example.org", "mailto:a@example.org"},
		{"a@example.org", "a@example.org"},
		{"javascript:alert(1)", "javascript:alert(1)"},
		{"report.pdf", "report.pdf"},
		{"localhost:8080", "localhost:8080"},
		{"docs/page", "docs/page"},
		{"#section", "#section"},
		{"", ""},
	}
	for _, c := range cases {
		if got := CompleteLinkURL(c.in); got != c.want {
			t.Errorf("CompleteLinkURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
