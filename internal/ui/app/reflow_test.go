// Copyright (C) 2026 Pingwink Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/config"
	"pingwink/internal/state"
	"pingwink/internal/ui/runtime"
)

func TestReadingWhileComposing(t *testing.T) {
	prefs := config.NewPrefsStore(t.TempDir(), config.DefaultPreferences())
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a := testAccount(t, t.Context(), func() int { return 0 })
		a.Store.WithLock(func(s *state.Store) {
			for i := range 80 {
				sender := id.UserID("@bob:test")
				if i%3 == 0 {
					sender = s.Account.UserID
				}
				s.UpsertMessageLocked("!garden:test", &state.Message{
					RoomID: "!garden:test", EventID: id.EventID(fmt.Sprintf("$line%d", i)),
					Body:      fmt.Sprintf("%d %s", i, strings.Repeat("garden path ", 7)),
					Timestamp: time.Unix(3700+int64(i), 0), Sender: sender,
				})
			}
		})
		return Pages{Design: runtime.BindDesign(cx, runtime.Desktop{}, prefs), Current: func() *runtime.Account { return a },
			Navigation: runtime.Navigation{Preferences: prefs.Get}}.Mount(cx)
	}, nsgotest.Size(1130, 660), nsgotest.Locale("en"))
	ui.Press("id:browser-room")
	ui.Settle()
	ui.ScrollTo("id:history", core.Point{Y: 1745})
	ui.Settle()
	ui.Type("id:composer", "ab🌱")
	ui.Select("id:composer", 4, 1)
	ui.Compose("id:composer", "猫")
	editor := ui.Find("id:composer").ID
	top := func() (string, core.Points) {
		t.Helper()
		start := ui.Find("id:history").WindowFrame().Origin.Y
		var first string
		var offset core.Points
		for _, v := range ui.QueryMounted("id:message") {
			frame := v.Parent.WindowFrame()
			y := frame.Origin.Y - start
			if y+frame.Size.Height > 0 && (first == "" || y < offset) {
				first, offset = v.Text, y
			}
		}
		if first == "" || first == "Hello" || offset > 60 {
			t.Fatalf("missing middle anchor: %q at %v", first, offset)
		}
		return first, offset
	}
	line, offset := top()
	for _, width := range []core.Points{410, 1130} {
		ui.Resize(width, 660)
		prefs.Update(func(p *config.Preferences) {
			p.ManualColor, p.Seed, p.Blur = true, 0x3a944a, !p.Blur
			p.Appearance, p.Language = config.AppearanceDark, "zh-Hans"
		})
		ui.Settle()
		if got, y := top(); got != line || y != offset {
			t.Fatalf("width %v: %q at %v became %q at %v", width, line, offset, got, y)
		}
		if v := ui.Find("id:composer"); v.ID != editor || !v.Focused || v.Text != "ab🌱" || v.Composing != "猫" || v.Selection != (core.TextRange{Start: 4, End: 1}) {
			t.Fatalf("width %v lost editing state", width)
		}
	}
	ui.Commit("id:composer", "猫")
	for _, width := range []core.Points{410, 1130} {
		ui.Resize(width, 660)
		ui.Key("ctrl+k")
		ui.Type("id:filter", "path")
		ui.Advance(time.Second / 60)
		ui.Key("escape")
		ui.Advance(time.Second / 60)
		if got, y := top(); got != line || y != offset {
			t.Fatalf("cancelling search at %v moved %q @ %v to %q @ %v", width, line, offset, got, y)
		}
	}
}
