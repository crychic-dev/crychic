// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestLightboxStageCursorShowsHandWhileImageCanPan(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		editing bool
		scale   float32
		panning bool
		want    core.Cursor
	}{
		{"fit", false, 1, false, core.CursorAuto},
		{"zoomed", false, 2.5, false, core.CursorGrab},
		{"dragging", false, 2.5, true, core.CursorGrabbing},
		{"editing", true, 2.5, true, core.CursorAuto},
	}
	for _, tc := range cases {
		if got := lightboxStageCursor(tc.editing, tc.scale, tc.panning); got != tc.want {
			t.Errorf("%s: cursor = %v, want %v", tc.name, got, tc.want)
		}
	}
}
