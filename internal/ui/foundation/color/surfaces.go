// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package color

import "github.com/nsgo-dev/nsgo/core"

// Surfaces are opaque before any deliberate backdrop composition.
type Surfaces struct {
	Window, Sidebar, Container, Card, Hover, Active core.Color
	Text, Secondary, Focus, Selection               core.Color
	Accent, OnAccent, Portrait, PortraitText        core.Color
	Feedback, FeedbackText                          core.Color
	Reading, Entry, Popup, Caret, Range             core.Color
	Link, Danger, Unread, UnreadText                core.Color
	HighContrast, ReduceTransparency                bool
}

type Pair struct{ Light, Dark Surfaces }

type SystemFacts struct {
	Accent                           core.Color
	HighContrast, ReduceTransparency bool
}

func System(f SystemFacts) Pair { return Source{}.Resolve(f) }
