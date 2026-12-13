// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package icons sizes symbolic artwork in logical text units.
package icons

import "github.com/nsgo-dev/nsgo/core"

// Glyph reserves the drawing's intrinsic aspect in layout. Explicit
// lengths opt out of Icon's fallback to its inherited font size.
func Glyph(cx *core.Scope, svg *core.SVG, height core.Points, ink func() core.Color) core.Icon {
	w, h := svg.Size()
	aspect := core.Points(1)
	if w > 0 && h > 0 {
		aspect = w / h
	}
	return core.Icon{SVG: svg, StyleFunc: func() core.Style {
		size := height * core.Points(cx.Env().FontScale())
		return core.Style{Width: core.Pt(size * aspect), Height: core.Pt(size), Color: ink()}
	}}
}
