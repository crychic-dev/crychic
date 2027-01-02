// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/ui/kit"
)

func TestGridMetricsFit(t *testing.T) {
	t.Parallel()
	metrics := gridMetrics{
		Padding: 20, Gap: 8, Pitch: 96 + 8,
		MinCols: 3, MaxCols: 6, Fallback: pickerGrid{cols: 4, tile: 92},
	}
	for _, test := range []struct {
		width core.Points
		want  pickerGrid
	}{
		{0, pickerGrid{cols: 4, tile: 92}},
		{20, pickerGrid{cols: 4, tile: 92}},
		{228, pickerGrid{cols: 3, tile: 64}},
		{426, pickerGrid{cols: 3, tile: 130}},
		{428, pickerGrid{cols: 4, tile: 96}},
		{429, pickerGrid{cols: 4, tile: 96.25}},
		{532, pickerGrid{cols: 5, tile: 96}},
		{636, pickerGrid{cols: 6, tile: 96}},
		{780, pickerGrid{cols: 6, tile: 120}},
	} {
		if got := metrics.Fit(test.width); got != test.want {
			t.Errorf("Fit(%v) = %+v, want %+v", test.width, got, test.want)
		}
	}
}

func TestGridFitScalesOnce(t *testing.T) {
	t.Parallel()
	const factor = 1.5
	for _, test := range []struct {
		name string
		got  pickerGrid
		want pickerGrid
	}{
		{"popover", pickerGridFor(factor, false, 900, kit.ScalePt(72, factor), kit.ScalePt(4, factor), 4, 1), pickerGrid{cols: 4, tile: 108}},
		{"unmeasured", pickerGridFor(factor, true, 24, kit.ScalePt(72, factor), kit.ScalePt(4, factor), 4, 1), pickerGrid{cols: 4, tile: 108}},
		{"stickers", pickerGridFor(factor, true, 588, kit.ScalePt(72, factor), kit.ScalePt(4, factor), 4, 1), pickerGrid{cols: 5, tile: 108}},
		{"inline", pickerGridFor(factor, true, 651, kit.ScalePt(40, factor), kit.ScalePt(2, factor), 7, 3), pickerGrid{cols: 10, tile: 60}},
		{"unicode", pickerGridFor(factor, true, 534, kit.ScalePt(36, factor), kit.ScalePt(2, factor), 8, 4), pickerGrid{cols: 9, tile: 54}},
		{"pack fallback", packGridFor(factor, 30), pickerGrid{cols: 4, tile: 138}},
		{"pack", packGridFor(factor, 642), pickerGrid{cols: 4, tile: 144}},
	} {
		if test.got != test.want {
			t.Errorf("%s at 150%% = %+v, want %+v", test.name, test.got, test.want)
		}
	}
}
