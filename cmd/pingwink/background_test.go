// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/config"
	paint "pingwink/internal/ui/foundation/color"
)

func TestChatPatternPickerAppliesAndPersists(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			dirs := localProfile(t)
			seedProfile(t, dirs)
			p := config.DefaultPreferences()

			if err := config.SavePreferences(dirs.Config, p); err != nil {
				t.Fatal(err)
			}
			var original bytes.Buffer
			pixels := image.NewRGBA(image.Rect(0, 0, 32, 19))
			pixels.SetRGBA(2, 3, color.RGBA{R: 186, A: 255})
			if err := png.Encode(&original, pixels); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "private-source.png")
			if err := os.WriteFile(path, original.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			t.Run("choose", func(t *testing.T) {
				ui, prefs := launch(t, dirs)
				ui.WaitFor("id:room-browser", 5*time.Second)
				if compact {
					ui.Resize(480, 800)
				}
				ui.Press("role:button /Garden/")
				ui.WaitFor("id:history >> text:Good morning", 5*time.Second)
				ui.Type("id:composer", "draft")
				ui.Settle()
				list, editor := ui.Find("id:history"), ui.Find("id:composer")
				bounds := list.WindowFrame()
				message := ui.Find("id:history >> text:Good morning").WindowFrame()
				checkReading := func() {
					t.Helper()
					for _, line := range []string{"Welcome to Garden", "Good morning"} {
						row := ui.QueryMounted("id:history >> text:" + line)
						if len(row) != 1 {
							t.Fatal("missing message")
						}
						v := row[0]
						body := v.Parent.Style.Background
						if byte(body) != 255 {
							t.Fatalf("photo can show through message: %08x", body)
						}
						selected := v.Props.SelectionColor.Over(body)
						plain, highlight, delta := paint.Contrast(v.TextStyle.Color.Over(body), body), paint.Contrast(v.TextStyle.Color.Over(selected), selected), paint.Contrast(body, selected)
						if plain < 4.5 || highlight < 4.5 || delta < 1.2 {
							t.Fatalf("message %08x on %08x selected %08x: %.4f %.4f %.4f", v.TextStyle.Color, body, selected, plain, highlight, delta)
						}
						t.Logf("compact=%t %s body %08x text %.4f selected %.4f delta %.4f", compact, prefs.Get().ChatPattern, body, plain, highlight, delta)
					}
				}
				if ui.Exists("id:chat-garden-backdrop") {
					t.Fatal("unexpected default pattern")
				}
				ui.Press("id:account-settings")
				ui.Press("id:settings-appearance")
				const key = "id:settings-chat-background"
				choose := func(label string) {
					t.Helper()
					ui.ScrollIntoView(key)
					ui.Press(key)
					ui.Settle()
					item := "role:menu >> label:" + label
					if ui.Find(item).Props.Role != core.RoleMenuItemRadio {
						t.Fatal("missing checked item role")
					}
					ui.Press(item)
					ui.Settle()
				}
				picks := 0
				var files []core.File
				ui.PickFiles = func(r nsgotest.FilePick) []core.File {
					picks++
					if r.Limit != 1 || len(r.Types) == 0 {
						t.Error("unrestricted picker")
					}
					return files
				}
				for _, tc := range []struct {
					label string
					want  config.ChatPattern
				}{
					{"Little Garden", config.ChatPatternGarden}, {"Starry Night", config.ChatPatternNight}, {"None", config.ChatPatternNone},
				} {
					choose(tc.label)
					if (len(ui.QueryMounted("id:chat-garden-backdrop")) != 0) != (tc.want == config.ChatPatternGarden) ||
						(len(ui.QueryMounted("id:chat-night-backdrop")) != 0) != (tc.want == config.ChatPatternNight) {
						t.Fatal("incorrect decoration", tc.label)
					}
					if tc.want != config.ChatPatternNone {
						checkReading()
					}
					choose("Custom image")
					if ui.Find("id:background-feedback").Text != "" {
						t.Fatal("picker cancellation left stale feedback")
					}
					prefs.Flush()
					if prefs.Get().ChatPattern != tc.want || config.LoadPreferences(dirs.Config).ChatPattern != tc.want {
						t.Fatal("picker cancellation changed pattern", tc.label)
					}
				}
				files = []core.File{{Path: path}}
				choose("Custom image")
				ui.WaitUntil(3*time.Second, func() bool { return len(ui.QueryMounted("id:chat-image-backdrop")) == 1 })
				before, err := os.Stat(prefs.BackgroundPath())
				if err != nil {
					t.Fatal(err)
				}
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
				for _, id := range []string{"id:chat-image-opacity", "id:chat-image-blur"} {
					ui.ScrollIntoView(id)
					ui.Focus(id)
					ui.Key("home")
					if id == "id:chat-image-opacity" && len(ui.QueryMounted("id:chat-image-backdrop")) != 0 {
						t.Fatal("zero opacity kept a visible image")
					}
					ui.Key("end")
				}
				ui.ScrollIntoView("id:chat-image-contain")
				ui.Press("id:chat-image-contain")
				ui.Settle()
				want := config.ChatImageOptions{Opacity: 100, Blur: config.MaxChatImageBlur, Contain: true}
				if got := prefs.Get().ChatImage; got != want {
					t.Fatal("image options", got)
				}
				choose("Custom image")
				ui.WaitUntil(3*time.Second, func() bool { return ui.Find("id:background-feedback").Text == "Could not use this background image" })
				after, err := os.Stat(prefs.BackgroundPath())
				if err != nil || !os.SameFile(before, after) || before.ModTime() != after.ModTime() || picks != 5 {
					t.Fatal("picker attempts or private copy changed", picks, err)
				}
				ui.Key("escape")
				ui.Settle()
				if got := ui.Find("id:history"); got.ID != list.ID || got.WindowFrame() != bounds {
					t.Fatal("list replaced or displaced")
				}
				if got := ui.Find("id:composer"); got.ID != editor.ID || got.Text != "draft" {
					t.Fatal("draft displaced")
				}
				if ui.Find("id:history >> text:Good morning").WindowFrame() != message {
					t.Fatal("message moved")
				}
				checkReading()
				bg := ui.Find("id:chat-image-backdrop")
				if bg.WindowFrame() != bounds || bg.Image.ResizeMode != core.Contain || bg.Image.BlurRadius != config.MaxChatImageBlur {
					t.Fatal("decoration geometry", bg.WindowFrame(), bounds)
				}
				prefs.Flush()
				if saved := config.LoadPreferences(dirs.Config); saved.ChatPattern != config.ChatPatternImage || saved.ChatImage != want {
					t.Fatal("lost image preferences")
				}
				raw, err := os.ReadFile(filepath.Join(dirs.Config, "preferences.json"))
				if err != nil || bytes.Contains(raw, []byte(path)) {
					t.Fatal("source path persistence")
				}
			})
			if t.Failed() {
				return
			}
			t.Run("restart", func(t *testing.T) {
				ui, _ := launch(t, dirs)
				ui.WaitFor("id:room-browser", 5*time.Second)
				if compact {
					ui.Resize(480, 800)
				}
				ui.Press("role:button /Garden/")
				ui.WaitFor("id:chat-image-backdrop", 4*time.Second)
				picture := ui.Find("id:chat-image-backdrop").Image
				if picture.Source.Pixels == nil || picture.Source.Pixels.Bounds() != pixels.Bounds() || picture.ResizeMode != core.Contain {
					t.Fatal("missing private still")
				}
			})
			t.Run("corrupt", func(t *testing.T) {
				if err := os.WriteFile(filepath.Join(dirs.Config, "chat-background.png"), []byte("bad"), 0600); err != nil {
					t.Fatal(err)
				}
				ui, _ := launch(t, dirs)
				ui.WaitFor("id:room-browser", 5*time.Second)
				if compact {
					ui.Resize(480, 800)
				}
				ui.Press("role:button /Garden/")
				ui.Press("id:account-settings")
				ui.Press("id:settings-appearance")
				ui.ScrollIntoView("id:background-feedback")
				ui.WaitUntil(time.Second, func() bool { return ui.Find("id:background-feedback").Text != "" })
				if len(ui.QueryMounted("id:chat-image-backdrop")) != 0 {
					t.Fatal("corrupt still rendered")
				}
			})
		})
	}
}
