// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/config"
	"crychic/internal/ui/kit"
)

func uiScaleForEnv(os core.OS, idiom core.Idiom, window core.Size, barTaken core.Points, pct int) float32 {
	return kit.BaseScaleForEnv(os, idiom, window, barTaken) * float32(config.NormalizeInterfaceScale(pct)) / 100
}

// Shell helpers without a widget scope use their own window's environment.
func (a *App) uiScale() float32 {
	if a.WindowController != nil && a.env.Scale != nil {
		return a.env.Scale()
	}
	return kit.Scale(a.chatRootScope())
}

func (a *App) uiPt(v core.Points) core.Points { return kit.ScalePt(v, a.uiScale()) }
