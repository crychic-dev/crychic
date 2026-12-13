// Copyright (C) 2026 Pingwink Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package color

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// hue computes only the CAM16 opponent angle under Material's standard
// viewing conditions. Matrix and breakpoints: Material Color Utilities,
// HctSolver and DynamicSchemePalettesDelegateImpl2025 (Apache-2.0).
func hue(seed core.Color) float64 {
	r, g, b := linear(byte(seed>>24))*100, linear(byte(seed>>16))*100, linear(byte(seed>>8))*100
	response := func(x float64) float64 { v := math.Pow(x, .42); return 400 * v / (v + 27.13) }
	l := response(.001200833568784504*r + .002389694492170889*g + .0002795742885861124*b)
	m := response(.0005891086651375999*r + .0029785502573438758*g + .0003270666104008398*b)
	s := response(.00010146692491640572*r + .0005364214359186694*g + .0032979401770712076*b)
	angle := math.Atan2((l+m-2*s)/9, (11*l-12*m+s)/11) * 180 / math.Pi
	if angle < 0 {
		return angle + 360
	}
	return angle
}

// HCTScheme takes relative hue and chroma. Use a fixed non-achromatic
// reference so even black and white seeds can request absolute chroma.
func tone(h, c float64, t float32) core.Color {
	const redHue, redChroma = 27.408225137158738, 113.35788739379781
	return (core.HCTScheme{Tone: [2]float32{t, t}, Hue: float32(h - redHue), Chroma: float32(c/redChroma - 1)}).Map(core.RGB(0xff0000))
}

func neutralTones(h float64, dark bool) tones {
	// Neutral, standard contrast, SPEC_2025. The desktop uses the non-watch palette.
	primary := 8.0
	if h >= 250 && h < 270 {
		primary = 12
	}
	offset := -32.0
	switch {
	case h < 38:
	case h < 105:
		offset = 26
	case h < 161:
		offset = 10
	case h < 204:
		offset = -39
	case h < 278:
		offset = 24
	case h < 333:
		offset = -15
	}
	danger := 12.0
	for i, end := range [...]float64{3, 13, 23, 33, 43, 153, 273, 360} {
		if h < end {
			danger = [...]float64{12, 22, 32, 12, 22, 32, 22, 12}[i]
			break
		}
	}
	levels := [...]float32{96, 98, 90, 94, 99, 98, 96, 10, 40}
	if dark {
		levels = [...]float32{14, 10, 6, 12, 18, 22, 16, 90, 80}
	}
	var n [8]core.Color
	for i := range n {
		n[i] = tone(h, 1.4, levels[i])
	}
	level := levels[8]
	return tones{window: n[0], reading: n[1], container: n[2], list: n[3], card: n[4], popup: n[5], field: n[6], text: n[7], action: tone(h, primary, level), link: tone(h, primary/2, level), unread: tone(h+offset, 20, level), danger: tone(danger, 50, level)}
}
