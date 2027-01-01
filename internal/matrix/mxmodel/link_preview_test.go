// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"

	"maunium.net/go/mautrix/event"
)

func TestLinkPreviewFromEvent(t *testing.T) {
	t.Parallel()
	if got := LinkPreviewFromEvent(&event.LinkPreview{ImageURL: "mxc://a/b"}, "https://x"); got != nil {
		t.Fatalf("image-only preview = %+v, want nil", got)
	}
	got := LinkPreviewFromEvent(&event.LinkPreview{Title: " T ", SiteName: "S", ImageURL: "mxc://a/b", ImageWidth: 640, ImageHeight: 480}, "https://x")
	if got == nil || got.Title != "T" || got.URL != "https://x" || got.ImageWidth != 640 || got.ImageHeight != 480 {
		t.Fatalf("got %+v", got)
	}
}
