// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"testing"
)

func TestSanitizeExportFilename(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, want string }{
		{"MyGO!!!!! 表情包", "MyGO!!!!! 表情包"},
		{"../../a\\b:c*?", "_.._a_b_c__"},
		{" \x00. ", "sticker-pack"},
		{"cats...  ", "cats"},
		{"con.notes", "_con.notes"},
		{"COM10", "COM10"},
		{strings.Repeat("猫", 41), strings.Repeat("猫", 40)},
	} {
		if got := ExportFilename(test.name, "sticker-pack"); got != test.want {
			t.Errorf("name %q: got %q, want %q", test.name, got, test.want)
		}
	}
}
