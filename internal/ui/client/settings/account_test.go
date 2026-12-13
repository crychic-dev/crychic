// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/color"
)

func TestIndex(t *testing.T) {
	var selected string
	a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		off := func() bool { return false }
		gtk.NewDesign(cx, func() color.Pair { return color.System(color.SystemFacts{}) }, off, off).Attach(cx)
		rows := []gtk.Row{{Key: "first", Label: func() string { return "Profile" }, Selected: func() bool { return true }, Activate: func() { selected = "first" }}, {Key: "second", Label: func() string { return "Appearance" }, Activate: func() { selected = "second" }}}
		return Account(cx, "@me:test", rows)
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	a.Find("text:@me:test")
	if !a.Find("id:first").Props.Selected {
		t.Fatal("missing current category")
	}
	a.Focus("id:first")
	a.Key("tab")
	a.Key("enter")
	if selected != "second" {
		t.Fatal("wrong keyboard order")
	}
}
