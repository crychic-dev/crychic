// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestGridMetricsFit(t *testing.T) {
	t.Parallel()
	metrics := GridMetrics{
		Padding: 20, Gap: 8, Pitch: 96 + 8,
		MinCols: 3, MaxCols: 6, Fallback: PickerGrid{Cols: 4, Tile: 92},
	}
	for _, test := range []struct {
		width core.Points
		want  PickerGrid
	}{
		{0, PickerGrid{Cols: 4, Tile: 92}},
		{20, PickerGrid{Cols: 4, Tile: 92}},
		{228, PickerGrid{Cols: 3, Tile: 64}},
		{426, PickerGrid{Cols: 3, Tile: 130}},
		{428, PickerGrid{Cols: 4, Tile: 96}},
		{429, PickerGrid{Cols: 4, Tile: 96.25}},
		{532, PickerGrid{Cols: 5, Tile: 96}},
		{636, PickerGrid{Cols: 6, Tile: 96}},
		{780, PickerGrid{Cols: 6, Tile: 120}},
	} {
		if got := metrics.Fit(test.width); got != test.want {
			t.Errorf("Fit(%v) = %+v, want %+v", test.width, got, test.want)
		}
	}
}
