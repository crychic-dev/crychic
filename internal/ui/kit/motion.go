// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

var SnappyCurve = core.Curve{X1: 0.16, Y1: 1, X2: 0.3, Y2: 1}

const (
	MotionMicro        = 120 * time.Millisecond
	MotionPopover      = 140 * time.Millisecond
	MotionQuick        = 160 * time.Millisecond
	MotionNormal       = 200 * time.Millisecond
	MotionPane         = 220 * time.Millisecond
	MotionNav          = 240 * time.Millisecond
	MotionDataBar      = 240 * time.Millisecond
	MotionDampingRatio = 0.96

	// Frame-rate caps for endless animations so high-refresh displays drop
	// to low-power pacing when nothing else moves.
	MotionLoopFPS  = 30
	MotionPulseFPS = 20
)

func TransitionBg() core.Transition {
	return core.Transition{
		Duration:   MotionMicro,
		Easing:     SnappyCurve,
		Properties: core.TransitionBackground,
	}
}

func TransitionBgOpacity() core.Transition {
	return core.Transition{
		Duration:   MotionMicro,
		Easing:     SnappyCurve,
		Properties: core.TransitionBackground | core.TransitionOpacity,
	}
}

func TransitionPopover() core.Transition {
	return core.Transition{
		Duration:   MotionPopover,
		Easing:     SnappyCurve,
		Properties: core.TransitionOpacity | core.TransitionTransform,
	}
}

func TransitionSuggest() core.Transition {
	return core.Transition{
		Duration:   MotionMicro,
		Easing:     SnappyCurve,
		Properties: core.TransitionOpacity | core.TransitionTransform,
	}
}

func TransitionMedia(properties core.TransitionProperty) core.Transition {
	return core.Transition{Duration: MotionQuick, Easing: SnappyCurve, Properties: properties}
}

func TransitionDataBar() core.Transition {
	return core.Transition{
		Duration:   MotionDataBar,
		Easing:     SnappyCurve,
		Properties: core.TransitionLayout | core.TransitionBackground,
	}
}

func TransitionFloatingPill() core.Transition {
	return core.Transition{
		Duration:   MotionQuick,
		Easing:     SnappyCurve,
		Properties: core.TransitionBackground | core.TransitionBorder,
	}
}
