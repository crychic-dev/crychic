// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestSettingsLiveMotion(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			f := newSettings(t, testWidth(compact))
			f.Press("id:account-settings")
			if compact {
				f.Press("id:settings-profile")
			}
			const key = "id:profile-status"
			f.Type(key, "ab")
			f.Select(key, 1, 2)
			f.Compose(key, "猫")
			id := f.Find(key).ID
			update := func(reduce bool) {
				t.Helper()
				f.SetEnvironment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, ReduceMotion: reduce})
				f.Advance(0)
				tr := f.Find("id:settings-close").Style.Transition
				if reduce && tr.Duration != 0 || !reduce && tr.Duration != 90*time.Millisecond {
					t.Fatalf("press feedback: %+v", tr)
				}
				if f.Find("id:settings").Style.Animation.Active() {
					t.Fatal("dialog replayed after interruption")
				}
				if v := f.Find(key); v.ID != id || !v.Focused {
					t.Fatal("editor replaced or focus lost")
				}
			}
			update(true)
			update(false)
			f.Commit(key, "猫")
			if f.Find(key).Text != "a猫" {
				t.Fatal("composition lost or committed twice")
			}
		})
	}
}
