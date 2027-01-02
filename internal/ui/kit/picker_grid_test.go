// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"testing"
)

func TestPickerGridForGrowsThenAddsColumns(t *testing.T) {
	t.Parallel()
	// The popover keeps its grid whatever its width.
	if g := PickerGridFor(1, false, 500, 72, 4, 4, 1); g != (PickerGrid{Cols: 4, Tile: 72}) {
		t.Fatalf("popover grid = %+v", g)
	}
	// Stickers: tiles grow until a fifth fits at 72, then never past five.
	if g := PickerGridFor(1, true, 360, 72, 4, 4, 1); g.Cols != 4 || g.Tile <= 72 {
		t.Fatalf("sticker grid at 360 = %+v, want 4 grown tiles", g)
	}
	if g := PickerGridFor(1, true, 400, 72, 4, 4, 1); g.Cols != 5 {
		t.Fatalf("sticker grid at 400 = %+v, want 5 columns", g)
	}
	if g := PickerGridFor(1, true, 520, 72, 4, 4, 1); g.Cols != 5 || g.Tile <= 72 {
		t.Fatalf("sticker grid at 520 = %+v, want 5 grown tiles", g)
	}
	// Inline: at most three more columns than the popover's seven.
	if g := PickerGridFor(1, true, 520, 40, 2, 7, 3); g.Cols != 10 {
		t.Fatalf("inline grid at 520 = %+v, want 10 columns", g)
	}
	// Narrower than the popover: the columns stay and the tiles shrink.
	if g := PickerGridFor(1, true, 240, 72, 4, 4, 1); g.Cols != 4 || g.Tile >= 72 {
		t.Fatalf("sticker grid at 240 = %+v, want 4 shrunk tiles", g)
	}
}
