// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/core"
)

// TouchInput reports whether cx's input is touch rather than a mouse: off
// the desktops, or on one whose mouse acts as touch (desktop.SetMouseAsTouch),
// which makes the pointer coarse.
func TouchInput(cx *core.Scope) bool {
	e := cx.Env()
	return !e.Desktop() || e.Pointer() == core.PointerCoarse
}

// Touch minima are in platform points or dp, independent of interface zoom.
func TouchTargetSize(cx *core.Scope, base core.Points) core.Points {
	size := Pt(cx, base)
	if cx == nil || !TouchInput(cx) {
		return size
	}
	if cx.Env().OS() == core.OSAndroid {
		return max(size, 48)
	}
	return max(size, 44)
}

func TouchHitSlop(cx *core.Scope, base core.Points) core.Edges {
	return core.All((TouchTargetSize(cx, base) - Pt(cx, base)) / 2)
}

// Adjacent controls can each claim at most half of the gap.
func RowTouchHitSlop(cx *core.Scope, base, gap core.Points) core.Edges {
	pad := (TouchTargetSize(cx, base) - Pt(cx, base)) / 2
	return EdgesXY(min(pad, Pt(cx, gap)/2), pad)
}
