// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package pixel

import (
	"image"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// DrawOver composites src over dst, mapping src coordinates to dst
// coordinates through m and sampling bilinearly.
func DrawOver(dst, src *image.RGBA, m f64.Aff3) {
	draw.BiLinear.Transform(dst, m, src, src.Rect, draw.Over, nil)
}
