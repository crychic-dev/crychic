// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"testing"
	"time"

	"pingwink/internal/config"
	"pingwink/internal/ui/foundation/color"
)

func TestDesktopColors(t *testing.T) {
	dirs := localProfile(t)
	seedProfile(t, dirs)
	ui, prefs := launch(t, dirs)
	ui.WaitFor("id:room-browser", 5*time.Second)
	ui.Press("role:button /Garden/")
	ui.WaitFor("id:history >> text:Good morning", 5*time.Second)
	ui.Type("id:composer", "unfinished")
	editor := *ui.Find("id:composer")
	ui.Press("id:account-settings")
	ui.Press("id:settings-appearance")
	choose := func(id string) {
		t.Helper()
		selector := "id:" + id
		ui.ScrollIntoView(selector)
		ui.Press(selector)
		ui.Settle()
		if !ui.Find(selector).Props.Checked {
			t.Fatal("not selected", id)
		}
	}
	choose("mode-dark")
	choose("source-manual")
	ui.ScrollIntoView("id:seed-red")
	ui.Focus("id:seed-red")
	ui.Key("home")
	ui.Key("right")
	ui.Settle()
	seed := prefs.Get().Seed
	if seed != (config.DefaultSeed&0xffff | 0x10000) {
		t.Fatalf("red channel: %06x", seed)
	}
	choose("source-auto")
	choose("source-manual")
	choose("blur")
	ui.ScrollIntoView("id:animations")
	ui.Press("id:animations")
	choose("language-zh")
	ui.Key("escape")
	got := ui.Find("id:composer")
	if got.ID != editor.ID || got.Text != editor.Text || got.Style.Background == editor.Style.Background {
		t.Fatalf("composer identity %t, draft retained %t, backgrounds %08x to %08x", got.ID == editor.ID, got.Text == editor.Text, editor.Style.Background, got.Style.Background)
	}
	want := color.Active(prefs.Get()).Resolve(color.SystemFacts{}).Dark
	if got.Style.Background != want.Entry || ui.Find("id:history").Style.Background != want.Reading {
		t.Fatal("seed didn't reach editor and timeline")
	}
	prefs.Flush()
	p := config.LoadPreferences(dirs.Config)
	if p.Language != "zh-Hans" || !p.ManualColor || p.Seed != seed || p.Appearance != config.AppearanceDark || !p.Blur || p.Animations {
		t.Fatal("restart lost a preference")
	}
}
