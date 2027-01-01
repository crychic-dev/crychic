// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"
)

func TestParseSlashCommand(t *testing.T) {
	t.Parallel()
	if name, args, ok := ParseSlashCommand("/me waves hello"); !ok || name != "me" || args != "waves hello" {
		t.Fatalf("got (%q, %q, %v)", name, args, ok)
	}
	if name, args, ok := ParseSlashCommand("/LEAVE"); !ok || name != "leave" || args != "" {
		t.Fatalf("got (%q, %q, %v)", name, args, ok)
	}
	if _, _, ok := ParseSlashCommand("//escaped slash"); ok {
		t.Fatalf("expected double-slash to not be parsed as command")
	}
	if _, _, ok := ParseSlashCommand("hello /me"); ok {
		t.Fatalf("expected mid-message slash to not be parsed as command")
	}
}
