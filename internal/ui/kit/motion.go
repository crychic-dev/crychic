// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"math"
	"strconv"
	"sync/atomic"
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

type MotionDirection int8

const (
	// MotionFromAbove starts slightly above its resting position (menus and
	// popovers opening downward from a trigger).
	MotionFromAbove MotionDirection = -1
	// MotionFromBelow starts slightly below its resting position (popovers
	// opening upward from a bottom trigger).
	MotionFromBelow MotionDirection = 1
)

var motionMatchSeq atomic.Uint64

// NextMotionMatchID scopes per-instance MatchIDs so sibling controls do not collide.
func NextMotionMatchID(prefix string) string {
	return prefix + "-" + strconv.FormatUint(motionMatchSeq.Add(1), 10)
}

func MotionLayoutSpring(response time.Duration) core.LayoutTransition {
	return core.LayoutTransition{
		Curve:        core.LayoutSpring,
		Response:     response,
		DampingRatio: MotionDampingRatio,
	}
}

func MotionIndicatorLayoutAnim() core.LayoutAnimation {
	tr := MotionLayoutSpring(160 * time.Millisecond)
	return core.LayoutAnimation{Update: &tr}
}

func MenuEnterStyle(cx *core.Scope, dir MotionDirection) core.Style {
	return core.Style{
		Opacity:   core.Alpha(0),
		Transform: core.Transform{Scale: 0.94, TranslateY: Pt(cx, core.Points(4*dir))},
	}
}

func MenuExitStyle() core.Style {
	return core.Style{
		Opacity:   core.Alpha(0),
		Transform: core.Transform{Scale: 0.97},
	}
}

func PopoverEnterStyle(cx *core.Scope, dir MotionDirection) core.Style {
	return core.Style{
		Opacity:   core.Alpha(0),
		Transform: core.Transform{Scale: 0.96, TranslateY: Pt(cx, core.Points(6*dir))},
	}
}

func PopoverExitStyle() core.Style {
	return core.Style{
		Opacity:   core.Alpha(0),
		Transform: core.Transform{Scale: 0.97},
	}
}

func MotionSwipeSpring() core.SpringConfig {
	const stiffness = 340
	return core.SpringConfig{Stiffness: stiffness, Damping: 2 * MotionDampingRatio * math.Sqrt(stiffness), Mass: 1}
}

// zeta ≈ 0.975 avoids overshoot on image zoom.
func MotionZoomSpring() core.SpringConfig {
	return core.SpringConfig{Stiffness: 380, Damping: 38, Mass: 1}
}
