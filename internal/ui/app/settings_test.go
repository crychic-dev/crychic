// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/config"
	"pingwink/internal/matrix"
	"pingwink/internal/state"
	"pingwink/internal/ui/features/account/profile"
	"pingwink/internal/ui/runtime"
)

type change struct {
	value  string
	result chan error
	ctx    context.Context
}

type settingsTest struct {
	*nsgotest.App
	status  chan change
	account *runtime.Account
	prefs   *config.PrefsStore
	refresh func()
}

func testWidth(compact bool) core.Points {
	if compact {
		return 480
	}
	return 1100
}

func newSettings(t *testing.T, width core.Points) *settingsTest {
	t.Helper()
	initial := config.DefaultPreferences()
	f := &settingsTest{status: make(chan change, 4), prefs: config.NewPrefsStore(t.TempDir(), initial)}
	f.App = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		revision := core.NewSignal(cx, 0)
		f.refresh = func() { revision.Update(func(i int) int { return i + 1 }) }
		a := testAccount(t, t.Context(), revision.Get)
		f.account = a
		a.Store.WithLock(func(s *state.Store) { s.Account.DisplayName = "Alice"; s.Account.TimeZone = "Local" })
		a.Profile = profile.Operations{
			AllowName: func() bool { return true }, AllowZone: func() bool { return true },
			ValidZone: func(s string) bool { _, ok := matrix.ParseTimeZone(s); return ok },
			Name:      func(context.Context, string) error { t.Error("unrequested name write"); return nil },
			Zone:      func(context.Context, string) error { t.Error("invalid zone reached service"); return nil },
			Status: func(ctx context.Context, v string) error {
				op := change{v, make(chan error, 1), ctx}
				select {
				case f.status <- op:
				case <-ctx.Done():
					return ctx.Err()
				}
				select {
				case err := <-op.result:
					return err
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		}
		nav := runtime.Navigation{Preferences: f.prefs.Get, SaveAppearance: f.prefs.Update}
		return Pages{Design: runtime.BindDesign(cx, runtime.Desktop{}, f.prefs), Current: func() *runtime.Account { return a }, Navigation: nav}.Mount(cx)
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}), nsgotest.Size(width, 820), nsgotest.Locale("en"))
	return f
}

func (f *settingsTest) next(t *testing.T) change {
	t.Helper()
	select {
	case op := <-f.status:
		return op
	case <-time.After(2 * time.Second):
		t.Fatal("missing presence write")
	}
	return change{}
}

func TestSettingsFieldIndependence(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			f := newSettings(t, testWidth(compact))
			f.Press("id:browser-room")
			f.Type("id:composer", "stay")
			f.Press("id:account-settings")
			if compact {
				f.Press("id:settings-profile")
			}
			const status = "id:profile-status"
			const zone = "id:profile-zone"
			if f.Find(zone).Text != "" {
				t.Fatal("invalid zone seeded")
			}
			f.Type(status, " A ")
			f.Type(zone, "not/a-zone")
			f.Submit(zone)
			zoneID := f.Find(zone).ID
			statusID := f.Find(status).ID
			check := func() {
				if got := f.Find(zone); got.ID != zoneID || got.Text != "not/a-zone" || !got.Props.Invalid || f.Find(zone+"-feedback").Text == "" {
					t.Fatal("zone draft or validation lost")
				}
				if got := f.Find(status); got.ID != statusID || got.Text != " A " {
					t.Fatal("presence draft replaced")
				}
			}
			check()
			f.Press("id:name-edit")
			if !f.Find("id:profile-name").Focused {
				t.Fatal("explicit edit did not focus name")
			}
			check()
			f.Type("id:profile-name", "+")
			f.Press("id:name-cancel")
			check()
			f.Press("text:Presence message")
			if !f.Find(status).Focused || len(f.status) != 0 {
				t.Fatal("label did not focus its input independently")
			}
			before := f.Find(status).Frame
			suffix := f.Find(status + "-save")
			if suffix.Props.Label != "Set status" {
				t.Fatalf("missing suffix name: %q", suffix.Props.Label)
			}
			f.Submit(status)
			op := f.next(t)
			if f.Find(status).Frame != before || f.Find(status+"-save").ID != suffix.ID {
				t.Fatal("pending state displaced field")
			}
			if op.value != "A" || !f.Find(status+"-save").Props.Busy || !f.Find(status+"-save").Props.Disabled || !f.Find(status).Focused {
				t.Fatal("wrong submission, focus or pending affordance")
			}
			f.Clear(status)
			f.Type(status, "B")
			f.Submit(status)
			if !f.Find(status).Focused {
				t.Fatal("busy Enter blurred field")
			}
			op.result <- nil
			f.WaitUntil(time.Second, func() bool { return !f.Find(status + "-save").Props.Busy })
			if f.Exists("id:toast") || f.Find(status).ID != statusID || f.Find(status).Text != "B" || f.Find(status+"-save").Props.Disabled || len(f.status) != 0 {
				t.Fatal("stale success consumed newer draft or duplicated write")
			}
			f.Press(status + "-save")
			op = f.next(t)
			if op.value != "B" {
				t.Fatal("wrong retry value")
			}
			op.result <- errors.New("private detail")
			f.WaitUntil(time.Second, func() bool { return !f.Find(status + "-save").Props.Busy })
			if f.Find(status+"-feedback").Text != "Could not save changes. Try again." || f.Find(status).Text != "B" {
				t.Fatal("failure leaked or erased text")
			}
			f.Press(status + "-save")
			op = f.next(t)
			op.result <- nil
			f.WaitUntil(time.Second, func() bool { return !f.Find(status + "-save").Props.Busy })
			if !f.Find(status+"-save").Props.Disabled || f.Find(status+"-feedback").Text != "" {
				t.Fatal("retry did not recover")
			}
			if f.Find("id:toast").Props.Label != "Status updated" {
				t.Fatal("missing confirmation")
			}
			f.Advance(3 * time.Second)
			if f.Exists("id:toast") {
				t.Fatal("confirmation did not expire")
			}
			f.Key("escape")
			f.Find("id:confirm-discard")
			f.Key("escape")
			if f.Exists("id:confirm-discard") || f.Find(zone).Text != "not/a-zone" {
				t.Fatal("Escape closed two layers")
			}
			f.PressAt("id:settings-backdrop", core.Point{X: 2, Y: 2})
			f.Press("id:keep-editing")
			f.Press("id:settings-close")
			f.Press("id:discard")
			if f.Exists("id:settings") || f.Find("id:composer").Text != "stay" {
				t.Fatal("wrong return")
			}
		})
	}
}

func TestProfileRevisionsAndClose(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			f := newSettings(t, testWidth(compact))
			open := func() {
				f.Press("id:account-settings")
				if compact {
					f.Press("id:settings-profile")
				}
			}
			open()
			const key = "id:profile-status"
			f.Type(key, " A ")
			f.Submit(key)
			op := f.next(t)
			f.Clear(key)
			f.Type(key, " B ")
			f.Clear(key)
			f.Type(key, " A ")
			op.result <- nil
			f.WaitUntil(time.Second, func() bool { return !f.Find(key + "-save").Props.Busy })
			if f.Find(key).Text != " A " || f.Find(key+"-save").Props.Disabled {
				t.Fatal("equal re-edit normalized")
			}
			f.Submit(key)
			op = f.next(t)
			f.Compose(key, "猫")
			op.result <- nil
			f.WaitUntil(time.Second, func() bool { return !f.Find(key + "-save").Props.Busy })
			if f.Find(key).Text != " A " || f.Find(key).Composing != "猫" {
				t.Fatal("preedit was replaced")
			}
			f.Commit(key, "猫")
			if f.Find(key).Text != " A 猫" {
				t.Fatal("uncommitted or duplicate composition")
			}
			f.Submit(key)
			op = f.next(t)
			f.Key("escape")
			f.PressAt("id:confirm-discard-backdrop", core.Point{X: 2, Y: 2})
			if f.Exists("id:confirm-discard") || !f.Find(key).Focused {
				t.Fatal("did not return to editing")
			}
			f.Press("id:settings-close")
			f.Press("id:discard")
			if op.ctx.Err() == nil {
				t.Fatal("closed visit still active")
			}
			open()
			f.Type(key, "fresh")
			op.result <- nil
			f.Settle()
			if f.Find(key).Text != "fresh" {
				t.Fatal("old visit reached the next form")
			}
		})
	}
}

func TestSettingsLiveResize(t *testing.T) {
	for _, w := range []core.Points{440, 1120} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[w < 600], func(t *testing.T) {
			f := newSettings(t, w)
			f.Press("id:account-settings")
			if w < 600 {
				f.Press("id:settings-profile")
				if !f.Find("id:settings-back").Focused {
					t.Fatal("missing Back focus")
				}
			}
			f.Type("id:profile-status", "local")
			f.Select("id:profile-status", 1, 4)
			field := f.Find("id:profile-status")
			f.Resize(580, 780)
			if got := f.Find("id:profile-status"); got.ID != field.ID || got.Selection.Start != 1 || got.Selection.End != 4 || !got.Focused {
				t.Fatal("resize replaced input")
			}
			f.Press("id:settings-back")
			if !f.Find("id:settings-profile").Focused {
				t.Fatal("Back lost initiating row")
			}
			f.Press("id:settings-appearance")
			f.Focus("id:mode-system")
			row := f.Find("id:mode-light").ID
			f.Key("down")
			if got := f.Find("id:mode-light"); got.ID != row || !got.Focused || !got.Props.Checked || f.prefs.Get().Appearance != config.AppearanceLight {
				t.Fatal("keyboard change replaced the row")
			}
			f.Press("id:mode-dark")
			f.Settle()
			if f.prefs.Get().Appearance != config.AppearanceDark || !f.Find("id:mode-dark").Props.Checked {
				t.Fatal("coupled preference")
			}
			f.Press("id:settings-back")
			f.Find("id:account-index")
			if !f.Find("id:settings-appearance").Focused {
				t.Fatal("wrong return target")
			}
			f.Press("id:settings-profile")
			if f.Find("id:profile-status").Text != "local" {
				t.Fatal("resize lost profile draft")
			}
			f.Press("id:settings-back")
			f.Press("id:settings-appearance")
			f.Press("id:source-manual")
			if f.prefs.Get().Appearance != config.AppearanceDark || !f.prefs.Get().ManualColor {
				t.Fatal("source unexpectedly changed polarity")
			}
			f.Press("id:settings-close")
			f.Press("id:discard")
			if !f.Find("id:account-settings").Focused {
				t.Fatal("invoker not focused")
			}
		})
	}
}

func TestScrolledSettings(t *testing.T) {
	f := newSettings(t, 1040)
	f.Press("id:browser-room")
	f.Press("id:account-settings")
	f.Press("id:settings-appearance")
	f.Resize(1040, 320)
	f.Focus("id:mode-system")
	f.ScrollTo("id:settings-detail", core.Point{Y: 18})
	detail := f.Find("id:settings-detail")
	id, offset := detail.ID, detail.Offset.Y
	if offset <= 0 {
		t.Fatal("test did not scroll")
	}
	for _, key := range []string{"down", "up"} {
		f.Key(key)
		if d := f.Find("id:settings-detail"); d.ID != id || d.Offset.Y != offset {
			t.Fatal("polarity change lost scroll position")
		}
	}
	f.Resize(450, 670)
	f.Key("escape")
	if !f.Find("id:account-settings").Focused {
		t.Fatal("missing compact replacement invoker")
	}
}

func TestResizeDuringPreedit(t *testing.T) {
	f := newSettings(t, 1040)
	f.Press("id:browser-room")
	f.Type("id:composer", "notes")
	f.Select("id:composer", 1, 3)
	before := f.Find("id:composer").ID
	f.Compose("id:composer", "猫")
	f.Resize(440, 670)
	f.prefs.Update(func(p *config.Preferences) {
		p.ManualColor = true
		p.Seed = 0x89cc22
		p.Language = "zh-Hans"
		p.Appearance = config.AppearanceDark
		p.Blur = true
		p.Animations = false
	})
	f.Settle()
	f.Resize(1040, 670)
	if got := f.Find("id:composer"); got.ID != before || got.Composing != "猫" || got.Text != "notes" || got.Selection.Start != 1 || got.Selection.End != 3 || !got.Focused {
		t.Fatal("a layout or preference change disturbed composition")
	}
	f.Commit("id:composer", "猫")
	if got := f.Find("id:composer"); got.Text != "n猫es" {
		t.Fatalf("preedit lost or duplicated: %q", got.Text)
	}
}
