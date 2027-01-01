// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"
	"testing"
)

func TestSuggestImagePackShortcode(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"Blob Cat (1).png": "Blob_Cat_1_png",
		"可爱 cat":           "cat",
		"可爱":               "",
		"__a--b__":         "a--b",
		"blob_cat":         "blob_cat",
	} {
		if got := SuggestImagePackShortcode(raw); got != want {
			t.Errorf("SuggestImagePackShortcode(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := SuggestImagePackShortcode(strings.Repeat("ab ", 60)); len(got) > 100 || !ValidImagePackShortcode(got) {
		t.Errorf("long suggestion %q is not a valid shortcode", got)
	}
}
