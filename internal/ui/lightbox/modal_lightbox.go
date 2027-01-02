// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

import (
	"github.com/nsgo-dev/nsgo/core"
)

// Profile media can open above a message viewer. Each dialog owns its
// target and zoom origin until its closing transition finishes.
type Session struct {
	*core.Signal[*Target]
	Origin *core.Signal[*Origin]
}

func NewSession(cx *core.Scope) *Session {
	return &Session{
		Signal: core.NewSignal[*Target](cx, nil),
		Origin: core.NewSignal[*Origin](cx, nil),
	}
}
