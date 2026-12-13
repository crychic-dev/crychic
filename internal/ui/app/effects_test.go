// Copyright (C) 2026 Pingwink Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestIndependentEffects(t *testing.T) {
	f := newSettings(t, 1100)
	f.Press("id:browser-room")
	f.Type("id:composer", "unfinished")
	field := f.Find("id:composer").ID
	f.Press("id:account-settings")
	f.Press("id:settings-appearance")
	check := func(blur, animations bool) {
		t.Helper()
		f.Settle()
		for _, sel := range []string{"id:settings", "id:bubble", "id:message", "id:composer"} {
			v := f.Find(sel)
			var n int
			if fx := v.Style.Effects; fx != nil {
				n = len(fx.BackdropFilters)
				if len(fx.Filters) != 0 {
					t.Fatal(sel, "foreground filtered")
				}
			}
			enabled := blur && (sel == "id:settings" || sel == "id:bubble")
			if n > 1 || (n == 1) != enabled {
				t.Fatalf("%s backdrop count %d, blur=%t", sel, n, blur)
			}
		}
		f.ScrollIntoView("id:settings-chat-background")
		f.Press("id:settings-chat-background")
		panels := 0
		for v := f.Find("id:pattern-garden"); v != nil; v = v.Parent {
			if fx := v.Style.Effects; fx != nil {
				panels += len(fx.BackdropFilters)
				if len(fx.Filters) != 0 {
					t.Fatal("menu foreground filtered")
				}
			}
		}
		if (panels > 0) != blur {
			t.Fatalf("popup backdrop count %d, blur=%t", panels, blur)
		}
		f.Key("escape")
		if got := f.Find("id:settings-close").Style.Transition.Duration; (got > 0) != animations {
			t.Fatalf("transition duration=%v animations=%t", got, animations)
		}
		if f.Find("id:composer").ID != field || f.Find("id:composer").Text != "unfinished" {
			t.Fatal("background editor lost")
		}
	}
	toggle := func(key string) {
		t.Helper()
		f.ScrollIntoView(key)
		f.Focus(key)
		if v := f.Find(key); v.Props.Role != core.RoleSwitch || v.Props.Label == "" {
			t.Fatal("missing switch semantics", key)
		}
		f.Key("space")
	}
	check(false, true)
	toggle("id:blur")
	check(true, true)
	toggle("id:animations")
	check(true, false)
	toggle("id:blur")
	check(false, false)
	toggle("id:animations")
	check(false, true)
}
