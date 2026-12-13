// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/ui/foundation/color"
)

func TestPoliteStatusDuringPreedit(t *testing.T) {
	var show func(string)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		off := func() bool { return false }
		NewDesign(cx, func() color.Pair { return color.System(color.SystemFacts{}) }, off, off).Attach(cx)
		message := core.NewSignal(cx, "")
		show = message.Set
		return core.View{Style: Fill(), Children: []core.Node{core.Input{TestID: "typing"}, Toast(cx, message.Get)}}
	}, nsgotest.Size(450, 280), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	app.Type("id:typing", "text")
	app.Compose("id:typing", "猫")
	start := app.Find("id:typing").Frame
	var first core.NodeID
	for _, msg := range []string{"Saved", "Changed", ""} {
		app.Post(func() { show(msg) })
		app.Settle()
		if msg != "" {
			toast := app.Find("id:toast")
			if toast.Props.Role != core.RoleStatus || toast.Props.Label != msg || first != 0 && first != toast.ID {
				t.Fatal("incorrect or duplicate status")
			}
			first = toast.ID
		} else if app.Exists("id:toast") {
			t.Fatal("status not removed")
		}
		if v := app.Find("id:typing"); v.Frame != start || v.Composing != "猫" || !v.Focused {
			t.Fatal("feedback moved or interrupted the field")
		}
	}
}

func TestSiblingActions(t *testing.T) {
	var submit, suffix int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		off := func() bool { return false }
		NewDesign(cx, func() color.Pair { return color.System(color.SystemFacts{}) }, off, off).Attach(cx)
		b := Apply(cx, "apply", func() string { return "Apply" }, func() { suffix++ }, off, off)
		return Field(cx, core.Input{TestID: "edit", Label: "Message", OnSubmit: func(string) { submit++ }, SubmitBehavior: core.SubmitBehaviorSubmit}, b)
	}, nsgotest.Size(440, 300), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	app.Press("text:Message")
	if !app.Find("id:edit").Focused {
		t.Fatal("missing label relationship")
	}
	app.Key("enter")
	app.Key("tab")
	if !app.Find("id:apply").Focused || submit != 1 || suffix != 0 {
		t.Fatal("primary dispatched twice or lost tab order")
	}
	app.Key("enter")
	app.Press("id:apply")
	if submit != 1 || suffix != 2 {
		t.Fatal("suffix fired the primary action")
	}
}
