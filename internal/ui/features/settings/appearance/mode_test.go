// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/config"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/color"
)

func TestMissingAppearanceOperation(t *testing.T) {
	a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		off := func() bool { return false }
		gtk.NewDesign(cx, func() color.Pair { return color.System(color.SystemFacts{}) }, off, off).Attach(cx)
		return Options{Values: func() Values { return From(config.DefaultPreferences()) }}.Page(cx)
	})
	if !a.Find("id:mode-system").Props.Checked || !a.Find("id:mode-dark").Props.Disabled || !a.Find("id:source-auto").Props.Checked || !a.Find("id:source-manual").Props.Disabled {
		t.Fatal("incorrect group defaults")
	}
}
