// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package color

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Contrast compares opaque sRGB samples after composition (WCAG 2.2).
func Contrast(a, b core.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func linear(component byte) float64 {
	v := float64(component) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func luminance(c core.Color) float64 {
	return .2126*linear(byte(c>>24)) + .7152*linear(byte(c>>16)) + .0722*linear(byte(c>>8))
}

// Mix in byte space to test exactly what will be drawn, including rounding.
func mix(a, b core.Color, step int) core.Color {
	channel := func(shift uint) core.Color {
		x, y := int(byte(a>>shift)), int(byte(b>>shift))
		return core.Color((x*(255-step)+y*step+127)/255) << shift
	}
	return channel(24) | channel(16) | channel(8) | 0xff
}

// All supplied surfaces belong to the same polarity. Find the smallest
// correction toward the legible endpoint; never apply this to user overrides.
func legible(ink, endpoint core.Color, minimum float64, surfaces ...core.Color) core.Color {
	valid := func(c core.Color) bool {
		for _, bg := range surfaces {
			if Contrast(c, bg) < minimum {
				return false
			}
		}
		return true
	}
	if valid(ink) {
		return ink
	}
	lo, hi := 0, 255
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if valid(mix(ink, endpoint, mid)) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return mix(ink, endpoint, hi)
}

func onFill(fill core.Color) core.Color {
	black, white := core.RGB(0), core.RGB(0xffffff)
	if Contrast(black, fill) > Contrast(white, fill) {
		return black
	}
	return white
}
