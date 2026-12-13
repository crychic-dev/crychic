// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/locales"
)

func TestAppearanceOnResize(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			f := newSettings(t, testWidth(compact))
			f.Press("id:account-settings")
			f.Press("id:settings-appearance")
			press := func(key string) {
				t.Helper()
				f.ScrollIntoView("id:" + key)
				f.Press("id:" + key)
				f.Settle()
				if v := f.Find("id:" + key); !v.Props.Checked || v.Props.Role != core.RoleRadio || v.Props.Label == "" {
					t.Fatal("missing checked radio", key)
				}
			}
			press("source-manual")
			for _, channel := range []string{"red", "green", "blue"} {
				sel := "id:seed-" + channel
				f.ScrollIntoView(sel)
				f.Focus(sel)
				f.Key("end")
			}
			f.Settle()
			if f.prefs.Get().Seed != 0xffffff {
				t.Fatalf("RGB control failed: %06x", f.prefs.Get().Seed)
			}
			press("source-auto")
			if f.Exists("id:seed-color") || f.prefs.Get().Seed != 0xffffff {
				t.Fatal("manual color lost or stale picker")
			}
			f.Resize(360, 680)
			f.SetEnvironment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, FontScale: 1.6, PixelRatio: 2})
			f.ScrollIntoView("id:language-en")
			f.Focus("id:language-auto")
			f.Key("down")
			if !f.Find("id:language-en").Focused || f.prefs.Get().Language != "en" {
				t.Fatal("could not enter language group from checked row")
			}
			before := f.Find("id:language-zh").ID
			f.Key("down")
			f.Settle()
			if v := f.Find("id:language-zh"); v.ID != before || !v.Focused || !v.Props.Checked || f.prefs.Get().Language != "zh-Hans" {
				t.Fatal("language change replaced focus or selection")
			}
			if f.Find("id:color-source").Props.Label != locales.In("zh-Hans").AppearanceColorScheme() {
				t.Fatal("group retained stale language")
			}
			f.Key("up")
			f.Settle()
			if f.prefs.Get().Language != "en" || !f.Find("id:language-en").Focused {
				t.Fatal("language navigation changed client")
			}
		})
	}
}
