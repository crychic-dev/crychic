// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/ui/foundation/motion"
)

// Dialog delegates modal focus containment and dismissal to the same
// controlled base dialog for Escape, outside presses and explicit close.
func Dialog(cx *core.Scope, key string, open func() bool, close func(), label func() string, children ...core.Node) base.Dialog {
	enter := motion.Opening(cx, func() bool { return ReducedMotion(cx) }, open)
	return base.Dialog{TestID: key, Open: open, LabelFunc: label, OnOpenChange: func(next bool, _ base.Reason) {
		if !next {
			close()
		}
	},
		BackdropTestID: key + "-backdrop", BackdropStyle: core.Style{Background: core.RGBA(0, .32)},
		PopupStyleFunc: func() core.Style {
			return Backdrop(cx, core.Style{Width: core.Pct(94), MaxWidth: core.Pt(540), MaxHeight: core.Pct(92), Padding: core.All(18), Gap: 12,
				CornerRadius: 24, Background: Colors(cx).Popup, Animation: enter()})
		}, Children: children}
}

// ReturnFocus waits for the modal to leave the committed tree. An
// immediate focus command would still target a view below the modal.
func ReturnFocus(cx *core.Scope, target *core.Ref, current func() bool) {
	target.Measure(func(_, bounds core.Bounds, ok bool) {
		if !ok || cx.Disposed() || bounds.Size.Width <= 0 || bounds.Size.Height <= 0 || !current() {
			return
		}
		if focus := core.FocusedRef(cx); focus == nil || !focus.HoldsFocus() {
			target.Focus()
		}
	})
}

// Preferences lets the visit decide whether a close request needs
// confirmation. base.Dialog otherwise latches user dismissal immediately.
func Preferences(cx *core.Scope, open func() bool, close func(), label func() string, children ...core.Node) base.Dialog {
	d := Dialog(cx, "settings", open, close, label, children...)
	d.NoCloseOnEscape = true
	d.NoCloseOnBackdropPress = true
	d.OnCancel = close
	popup := d.PopupStyleFunc
	d.PopupStyleFunc = func() core.Style {
		s := popup()
		s.Height, s.MaxWidth, s.MaxHeight = core.Pct(92), core.Pt(960), core.Pt(768)
		return s
	}
	return d
}
