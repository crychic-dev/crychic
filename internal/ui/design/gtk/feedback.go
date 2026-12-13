// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/base/toast"
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/ui/foundation/motion"
	"pingwink/internal/ui/foundation/typography"
)

// Toast is deliberately not a live region inside another live region.
// The caller owns the result, replacement and dismissal.
func Toast(cx *core.Scope, message func() string) core.Node {
	return core.Show{When: func() bool { return message() != "" }, Then: func(cx *core.Scope) core.Node {
		label := core.Text{ContentFunc: message, StyleFunc: func() core.Style { return core.Style{Color: Colors(cx).FeedbackText, FontSize: typography.Body.Size()} }}
		enter := motion.Opening(cx, func() bool { return ReducedMotion(cx) }, func() bool { return true })
		note := toast.Toast{TestID: "toast", SwipeDirection: toast.SwipeOff, Polite: true, LabelFunc: message,
			StyleFunc: func() core.Style {
				return Backdrop(cx, core.Style{Background: Colors(cx).Feedback, Animation: enter(), Padding: core.Symmetric(12, 18), CornerRadius: 12, MaxWidth: core.Pt(480)})
			}, Children: []core.Node{label}}
		return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(12), Right: core.Pt(12), Bottom: core.Pt(12), AlignItems: core.AlignCenter},
			PointerEvents: core.PointerEventsNone, Children: []core.Node{note}}
	}}
}
