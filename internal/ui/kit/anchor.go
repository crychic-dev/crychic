// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// anchorFlashTime is how long a setting found by a search stays marked.
const anchorFlashTime = 1500 * time.Millisecond

// Anchors lets a search reveal a row or group of the settings by its
// title.
type Anchors struct {
	// Reveal is the title to reveal, "" when none is asked for.
	Reveal *core.Signal[string]
	// Flash is the title of the row marked as found.
	Flash *core.Signal[string]
}

var AnchorsKey = core.NewKey[*Anchors]("crychic.settings-anchors", nil)

// Anchor makes node, a settings row or group titled title, one a
// search reveals; marked when mark is set. Outside the settings it is node.
func Anchor(cx *core.Scope, title func() string, node core.Node, mark bool) core.Node {
	anchors := AnchorsKey.Use(cx)
	if anchors == nil || title == nil {
		return node
	}
	v, ok := node.(core.View)
	if !ok {
		v = core.View{Children: []core.Node{node}}
	}
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	var flashTimer *ScopeTimer
	cx.Effect(func() {
		t := anchors.Reveal.Get()
		if t == "" || title() != t {
			return
		}
		cx.Untrack(func() {
			anchors.Reveal.Set("")
			// The page that holds the row lays out in the same turn.
			cx.Post(func() { ref.Reveal(core.RevealOptions{Vertical: core.ScrollAlignCenter, Animated: true}) })
			if mark {
				anchors.Flash.Set(t)
				if flashTimer == nil {
					flashTimer = NewScopeTimer(cx)
				}
				flashTimer.After(anchorFlashTime, func() {
					if anchors.Flash.GetUntracked() == t {
						anchors.Flash.Set("")
					}
				})
			}
		})
	})
	if !mark {
		return v
	}
	rowStyle := v.StyleFunc
	v.StyleFunc = func() core.Style {
		var s core.Style
		if rowStyle != nil {
			s = rowStyle()
		}
		s.Transition = core.Transition{Duration: MotionPane, Easing: SnappyCurve, Properties: core.TransitionBackground}
		if f := anchors.Flash.Get(); f != "" && f == title() {
			s.Background = Roles(cx).Active
		}
		return s
	}
	return v
}
