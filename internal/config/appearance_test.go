// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidAppearanceDoesNotOverwriteUnreadableInput(t *testing.T) {
	for _, raw := range []string{"{", `null`, `{"seed":"invalid","language":"zh-Hans","chat_pattern":"night"}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "preferences.json")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		p := LoadPreferences(dir)
		if raw[0] == '{' && len(raw) > 1 && (p.Language != "zh-Hans" || p.ChatPattern != ChatPatternNight) {
			t.Fatal("a malformed setting lost readable fields")
		}
		if err := SavePreferences(dir, p); err == nil {
			t.Fatal("unexpected overwrite permission")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != raw {
			t.Fatalf("original changed: %v", err)
		}
	}
}
