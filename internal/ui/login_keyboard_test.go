// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/secretstore/secretstoretest"
)

func TestAddAccountKeyboardDoesNotRecenterForm(t *testing.T) {
	t.Parallel()
	for _, os := range []core.OS{core.OSAndroid, core.OSIOS} {
		t.Run(string(os), func(t *testing.T) {
			env := core.Environment{OS: os, Idiom: core.IdiomPhone, Locale: "en-US", SafeArea: core.Edges{Top: 32, Bottom: 24}}
			a, _, _, _, app := newMultiAccountTestAppWith(t, &secretstoretest.Memory{}, nsgotest.Size(360, 844), nsgotest.Environment(env))
			a.startAddAccount(a.rootCx)
			waitUntil(t, app, "add account", func() bool { return a.addingAccount.Get() })
			app.Settle()
			const input = "id:login-body >> role:textbox"
			app.Type(input, "example.org")
			app.Settle()
			fieldY := func() core.Points {
				return app.Find(input).WindowFrame().Origin.Y + app.Find("id:login-body").Offset.Y
			}
			before := fieldY()
			for _, keyboard := range []core.Points{100, 300, 350, 0} {
				env.KeyboardHeight = keyboard
				app.SetEnvironment(env)
				app.Settle()
				if got := fieldY(); !near(got, before) {
					t.Errorf("keyboard=%v: field y before native scrolling = %v, want %v", keyboard, got, before)
				}
				if !app.Find(input).Focused {
					t.Fatal("homeserver field lost focus")
				}
			}
		})
	}
}
