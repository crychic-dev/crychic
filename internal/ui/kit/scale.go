// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	mobileBaseUIScale     float32     = 1.1
	mobileScaleRampStart  core.Points = 320
	mobileScaleRampEnd    core.Points = 360
	mobileTabletShortEdge core.Points = 600
	mobileScaleStepPct    int         = 2
	// ChromeMaxFontScale caps system font scaling on single-line chrome
	// titles, badges, and fixed-height bars so extreme Dynamic Type sizes
	// stay legible without clipping.
	ChromeMaxFontScale float32 = 1.35
)

// BaseScaleForEnv returns the default 100% interface scale for a device's
// form factor and usable window size. Phones on Android and iOS use 1.1x at
// standard widths (>= 360pt/dp), ramp linearly back to 1.0x across [320, 360]
// in quantized 2% steps so Display Zoom and compact screens do not clip chrome,
// and drop to 1.0x on tablet-sized unfolded foldables (short edge >= 600).
func BaseScaleForEnv(os core.OS, idiom core.Idiom, window core.Size, barTaken core.Points) float32 {
	if (os != core.OSAndroid && os != core.OSIOS) || idiom != core.IdiomPhone {
		return 1
	}
	if window.Width <= 0 || window.Height <= 0 {
		return mobileBaseUIScale
	}
	usableW := max(window.Width-barTaken, 0)
	shortEdge := min(usableW, window.Height)
	switch {
	case shortEdge >= mobileTabletShortEdge:
		return 1
	case shortEdge >= mobileScaleRampEnd:
		return mobileBaseUIScale
	case shortEdge <= mobileScaleRampStart:
		return 1
	default:
		t := float64(shortEdge-mobileScaleRampStart) / float64(mobileScaleRampEnd-mobileScaleRampStart)
		maxExtra := int(math.Round(float64(mobileBaseUIScale-1) * 100))
		steps := int(math.Round(t * float64(maxExtra) / float64(mobileScaleStepPct)))
		return float32(100+steps*mobileScaleStepPct) / 100
	}
}

func Scale(cx *core.Scope) float32 {
	if scale := EnvFor(cx).Scale; scale != nil {
		return scale()
	}
	if cx == nil {
		return 1
	}
	env := cx.Env()
	return BaseScaleForEnv(env.OS(), env.Idiom(), env.Window(), 0)
}

func Pt(cx *core.Scope, v core.Points) core.Points { return ScalePt(v, Scale(cx)) }

func ScalePt(base core.Points, factor float32) core.Points { return base * core.Points(factor) }

func EdgesXY(x, y core.Points) core.Edges {
	return core.Edges{Left: x, Right: x, Top: y, Bottom: y}
}
