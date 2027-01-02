// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

type PopupSpec struct {
	Open         func() bool
	OnOpenChange func(open bool, reason base.Reason)
	// CanPop yields platform Back to the enclosed nsgo stack.
	CanPop func() bool
	// LocalBack leaves a temporary mode without moving the dialog.
	LocalBack  func() func()
	Title      string
	TitleFunc  func() string
	Label      string
	LabelFunc  func() string
	Width      core.Points
	Height     core.Points
	MaxHeight  core.Points
	SizeFunc   func(win core.Size) (core.Points, core.Points)
	FullScreen func() bool
	// MobileFullScreen lets the dialog cover the whole window in mobile
	// layout mode (when the window is narrow enough that the room header
	// fits at most one tool). It keeps the dialog's header and footer and
	// clears the safe area and software keyboard; wider windows keep the
	// centered card.
	MobileFullScreen bool
	Immersive        bool
	// NativeHeader lets an immersive subpage own Back and Close while it is on top.
	NativeHeader func() bool
	// CustomMobileBack suppresses adwPopup's floating mobile back button on
	// Immersive dialogs that render their own inline back button (such as
	// global search and settings).
	CustomMobileBack bool
	SearchBack       *core.Signal[PopupCardBack]
	HeaderExtra      []core.Node
	Overlay          []core.Node
	Body             []core.Node
	Footer           []core.Node
	FooterVisible    func() bool
	Zoom             func() *PopupZoom
	// Layer lies over the dialog in the layer that holds it, as a picture
	// growing into it does.
	Layer []core.Node
	// OnClosed runs once the dialog has finished closing.
	OnClosed func()
}

// A shared picture transition owns both the opacity and the exit lifetime.
type PopupZoom struct {
	Progress       *core.AnimatedValue
	Closing        *core.Signal[bool]
	OnBackProgress func(core.BackProgress)
}

type PopupCardBack struct {
	Dragging bool
	Progress float32
}
