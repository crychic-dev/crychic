// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package licenses

import (
	"strings"
	"testing"

	"crychic"
)

func TestParseThirdPartyNotices(t *testing.T) {
	t.Parallel()
	sample := strings.Join([]string{
		"Third-party license notices",
		"",
		"Go runtime and standard library (go1.27.4)",
		"------------------------------------------",
		"",
		"src/vendor/golang.org/x/crypto/LICENSE",
		"",
		"Copyright 2009 The Go Authors.",
		"",
		"crychic",
		"-------",
		"",
		"LICENSE",
		"",
		"GNU AFFERO GENERAL PUBLIC LICENSE",
		"",
		"crychic/internal/hicli, copied from go.mau.fi/gomuks v0.0.0-abc",
		"---------------------------------------------------------------",
		"",
		"LICENSE",
		"",
		"Mozilla Public License Version 2.0",
		"",
		"1. Definitions",
		"--------------",
		"",
		"1.1. \"Contributor\"",
		"    means each individual.",
		"",
		"2. License Grants and Conditions",
		"--------------------------------",
		"",
		"2.1. Grants",
		"",
		"Each Contributor hereby grants You a license.",
		"",
		"10. Versions of the License",
		"---------------------------",
		"",
		"10.1. New Versions",
		"",
		"Mozilla Foundation is the license steward.",
		"",
		"github.com/nsgo-dev/nsgo v0.6.0 => github.com/crychic-dev/nsgo v0.0.0-123",
		"-------------------------------------------------------------------------",
		"",
		"LICENSE",
		"",
		"Apache License Version 2.0",
		"",
		"Noto Sans",
		"---------",
		"",
		"License: OFL-1.1",
		"",
		"SIL Open Font License",
		"",
	}, "\n")

	entries := parseThirdPartyNotices(sample)
	if len(entries) != 4 {
		t.Fatalf("got %d entries, want 4", len(entries))
	}

	want := []struct {
		title    string
		subtitle string
		contains string
	}{
		{"Go runtime and standard library", "go1.27.4", "The Go Authors"},
		{"crychic/internal/hicli", "copied from go.mau.fi/gomuks v0.0.0-abc", "10.1. New Versions"},
		{"github.com/nsgo-dev/nsgo", "v0.6.0 => github.com/crychic-dev/nsgo v0.0.0-123", "Apache License Version 2.0"},
		{"Noto Sans", "OFL-1.1", "SIL Open Font License"},
	}
	for i, w := range want {
		got := entries[i]
		if got.Title != w.title || got.subtitle != w.subtitle {
			t.Errorf("entry[%d] = (%q, %q), want (%q, %q)", i, got.Title, got.subtitle, w.title, w.subtitle)
		}
		if !strings.Contains(got.Text, w.contains) {
			t.Errorf("entry[%d] text missing %q", i, w.contains)
		}
		if len(got.blocks) == 0 {
			t.Errorf("entry[%d] produced no blocks", i)
		}
	}

	fallback := parseThirdPartyNotices("Custom plain notice text without underlined headers")
	if len(fallback) != 1 || fallback[0].Title != "" || !strings.Contains(fallback[0].Text, "Custom plain notice") {
		t.Fatalf("unexpected fallback parse result: %+v", fallback)
	}
}

func TestSplitLicenseBlocksBounds(t *testing.T) {
	t.Parallel()
	blocks := splitLicenseBlocks(crychic.License)
	if len(blocks) < 20 {
		t.Fatalf("AGPL split into only %d blocks, want many small blocks", len(blocks))
	}
	for i, b := range blocks {
		if len(b.text) > licenseBlockMaxBytes {
			t.Errorf("block[%d] len=%d exceeds %d", i, len(b.text), licenseBlockMaxBytes)
		}
		if n := strings.Count(b.text, "\n") + 1; n > licenseBlockMaxLines {
			t.Errorf("block[%d] lines=%d exceeds %d", i, n, licenseBlockMaxLines)
		}
	}
	if blocks[len(blocks)-1].gapAfter {
		t.Error("last block should not have trailing paragraph gap")
	}

	longPara := strings.Repeat("word ", 600) + "\n\nNext paragraph"
	longBlocks := splitLicenseBlocks(longPara)
	if len(longBlocks) < 3 {
		t.Fatalf("expected long paragraph to split into multiple chunks, got %d", len(longBlocks))
	}
	if longBlocks[0].gapAfter {
		t.Error("mid-paragraph continuation block should not set gapAfter")
	}
	if !longBlocks[len(longBlocks)-2].gapAfter {
		t.Error("final block of first paragraph should set gapAfter")
	}
}
