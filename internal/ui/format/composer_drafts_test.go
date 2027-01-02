// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClipUTF8KeepsWholeCharacters(t *testing.T) {
	t.Parallel()
	if got := ClipUTF8("short", 8); got != "short" {
		t.Fatalf("clipUTF8 changed a short string: %q", got)
	}
	long := strings.Repeat("下", 400) // 3 bytes each
	got := ClipUTF8(long, 1024)
	if len(got) > 1024 || !utf8.ValidString(got) || got != strings.Repeat("下", 341) {
		t.Fatalf("clipUTF8 = %d bytes, valid %v", len(got), utf8.ValidString(got))
	}
}
