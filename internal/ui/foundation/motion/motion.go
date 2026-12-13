// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package motion defines nonblocking transitions in logical time.
package motion

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	Press      = 90 * time.Millisecond
	Selection  = 140 * time.Millisecond
	Expand     = 180 * time.Millisecond
	Navigation = 220 * time.Millisecond
	Overlay    = 150 * time.Millisecond
)

// Fill limits interpolation to the control background. Text, focus and
// hit geometry always describe the current state.
func Fill(reduced bool, duration time.Duration) core.Transition {
	if reduced {
		return core.Transition{}
	}
	return core.Transition{Duration: duration, Easing: core.EaseOut, Properties: core.TransitionBackground}
}

var enter = core.CustomKeyframes(core.KeyframeStep{Scale: .97}, core.KeyframeStep{Scale: 1})

// Entrance never fades the surface or its contents.
func Entrance(reduced bool) core.KeyframeAnimation {
	if reduced {
		return core.KeyframeAnimation{}
	}
	return core.KeyframeAnimation{Keyframes: enter, Duration: Overlay, Iterations: 1, Easing: core.EaseOut}
}

// Opening suppresses a cancelled entrance until the next real opening.
// Re-enabling motion while reading a popup must not replay its entrance.
func Opening(cx *core.Scope, reduced, visible func() bool) func() core.KeyframeAnimation {
	blocked := false
	enabled := core.NewMemo(cx, func() bool {
		if !visible() {
			blocked = false
			return false
		}
		blocked = blocked || reduced()
		return !blocked
	})
	return func() core.KeyframeAnimation { return Entrance(!enabled.Get()) }
}

// Progress follows a boolean target, starting at the mounted state.
// Each effect run owns its animation, so a reversal or disposal cancels
// the old frame callback without resetting the displayed position.
func Progress(cx *core.Scope, reduced func() bool, duration time.Duration, active func() bool) func() float64 {
	target := func() float64 {
		if active() {
			return 1
		}
		return 0
	}
	position := core.NewSignal(cx, core.Untracked(cx, target))
	cx.Effect(func() {
		to := target()
		from := position.GetUntracked()
		if reduced() || from == to {
			position.Set(to)
			return
		}
		cx.Animate(duration, core.EaseOut, func(t float64) { position.Set(from + (to-from)*t) })
	})
	return position.Get
}
