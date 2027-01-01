// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/config"
)

const (
	mobileBaseUIScale     float32     = 1.1
	mobileScaleRampStart  core.Points = 320
	mobileScaleRampEnd    core.Points = 360
	mobileTabletShortEdge core.Points = 600
	mobileScaleStepPct    int         = 2
	// chromeMaxFontScale caps system font scaling on single-line chrome
	// titles, badges, and fixed-height bars so extreme Dynamic Type sizes
	// stay legible without clipping.
	chromeMaxFontScale float32 = 1.35
)

// baseUIScaleForEnv returns the default 100% interface scale for a device's
// form factor and usable window size. Phones on Android and iOS use 1.1x at
// standard widths (>= 360pt/dp), ramp linearly back to 1.0x across [320, 360]
// in quantized 2% steps so Display Zoom and compact screens do not clip chrome,
// and drop to 1.0x on tablet-sized unfolded foldables (short edge >= 600).
func baseUIScaleForEnv(os core.OS, idiom core.Idiom, window core.Size, barTaken core.Points) float32 {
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

func uiScaleForEnv(os core.OS, idiom core.Idiom, window core.Size, barTaken core.Points, pct int) float32 {
	return baseUIScaleForEnv(os, idiom, window, barTaken) * float32(config.NormalizeInterfaceScale(pct)) / 100
}

func uiScale(cx *core.Scope) float32 {
	if scale := uiEnvFor(cx).Scale; scale != nil {
		return scale()
	}
	if cx == nil {
		return 1
	}
	env := cx.Env()
	return baseUIScaleForEnv(env.OS(), env.Idiom(), env.Window(), 0)
}

func uiPt(cx *core.Scope, v core.Points) core.Points { return scalePt(v, uiScale(cx)) }

func scalePt(base core.Points, factor float32) core.Points { return base * core.Points(factor) }

// Shell helpers without a widget scope use their own window's environment.
func (a *App) uiScale() float32 {
	if a.WindowController != nil && a.env.Scale != nil {
		return a.env.Scale()
	}
	return uiScale(a.chatRootScope())
}

func (a *App) uiPt(v core.Points) core.Points { return scalePt(v, a.uiScale()) }
