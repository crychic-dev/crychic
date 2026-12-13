// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gtk

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/ui/foundation/color"
)

func TestRevealSelection(t *testing.T) {
	submitted := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pair := color.System(color.SystemFacts{})
		off := func() bool { return false }
		NewDesign(cx, func() color.Pair { return pair }, off, off).Attach(cx)
		v := core.NewSignal(cx, "")
		return Field(cx, core.Input{TestID: "secret", Masked: true, AutoComplete: core.AutoCompletePassword, Label: "Password", Value: v.Get, OnChange: v.Set, OnSubmit: func(string) { submitted++ }})
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}), nsgotest.Size(500, 300))
	const field = "id:secret"
	const toggle = "id:secret-reveal"
	if !app.Find(field).Input.Masked {
		t.Fatal("not masked initially")
	}
	app.Type(field, "a😀b")
	app.Select(field, 1, 3)
	id := app.Find(field).ID
	app.Compose(field, "字")
	if !app.Find(toggle).Props.Disabled {
		t.Fatal("reveal enabled during composition")
	}
	app.Compose(field, "")
	app.Press(toggle)
	if got := app.Find(field); got.ID != id || got.Input.Masked || got.Text != "a😀b" || got.Selection.Start != 1 || got.Selection.End != 3 || !app.Find(toggle).Props.Pressed {
		t.Fatalf("same node=%t masked=%t unchanged=%t selection=%v pressed=%t", got.ID == id, got.Input.Masked, got.Text == "a😀b", got.Selection, app.Find(toggle).Props.Pressed)
	}
	app.Press(toggle)
	if !app.Find(field).Input.Masked || submitted != 0 {
		t.Fatal("mask toggle submitted")
	}
}
