// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/core"
)

const (
	EntityPillMaxWidth      = core.Points(160)
	EntityPillTextMaxWidth  = core.Points(130)
	EntityPillAvatarSize    = core.Points(18)
	EntityPillCapsuleRadius = core.Points(999)
	EntityPillSpaceRadius   = core.Points(5) // shared by flush space avatar and pill ends
)

func EntityPillHeight(cx *core.Scope, textScale func() float32) core.Points {
	base := Pt(cx, EntityPillAvatarSize)
	if textScale == nil {
		return base
	}
	return max(base, ScalePt(base, textScale()))
}

func EntityPillCornerRadius(cx *core.Scope, textScale func() float32, roundedRect bool) core.Points {
	if !roundedRect {
		return Pt(cx, EntityPillCapsuleRadius)
	}
	base := Pt(cx, EntityPillSpaceRadius)
	if textScale == nil {
		return base
	}
	return max(base, ScalePt(base, textScale()))
}
