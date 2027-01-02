// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package imagepacks

import (
	"testing"

	"crychic/internal/ui/kit"
)

func TestGridFitScalesOnce(t *testing.T) {
	t.Parallel()
	const factor = 1.5
	for _, test := range []struct {
		name string
		got  kit.PickerGrid
		want kit.PickerGrid
	}{
		{"popover", kit.PickerGridFor(factor, false, 900, kit.ScalePt(72, factor), kit.ScalePt(4, factor), 4, 1), kit.PickerGrid{Cols: 4, Tile: 108}},
		{"unmeasured", kit.PickerGridFor(factor, true, 24, kit.ScalePt(72, factor), kit.ScalePt(4, factor), 4, 1), kit.PickerGrid{Cols: 4, Tile: 108}},
		{"stickers", kit.PickerGridFor(factor, true, 588, kit.ScalePt(72, factor), kit.ScalePt(4, factor), 4, 1), kit.PickerGrid{Cols: 5, Tile: 108}},
		{"inline", kit.PickerGridFor(factor, true, 651, kit.ScalePt(40, factor), kit.ScalePt(2, factor), 7, 3), kit.PickerGrid{Cols: 10, Tile: 60}},
		{"unicode", kit.PickerGridFor(factor, true, 534, kit.ScalePt(36, factor), kit.ScalePt(2, factor), 8, 4), kit.PickerGrid{Cols: 9, Tile: 54}},
		{"pack fallback", packGridFor(factor, 30), kit.PickerGrid{Cols: 4, Tile: 138}},
		{"pack", packGridFor(factor, 642), kit.PickerGrid{Cols: 4, Tile: 144}},
	} {
		if test.got != test.want {
			t.Errorf("%s at 150%% = %+v, want %+v", test.name, test.got, test.want)
		}
	}
}
