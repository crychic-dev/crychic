// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"testing/synctest"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/config"
)

func TestDesktopComposerSendAfterIMECommit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		os        core.OS
		key       string
		formatted bool
	}{
		{"Linux Ctrl", core.OSLinux, "ctrl+enter", true},
		{"Windows Ctrl", core.OSWindows, "ctrl+enter", true},
		{"macOS Ctrl", core.OSMacOS, "ctrl+enter", true},
		{"macOS Command", core.OSMacOS, "mod+enter", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				env := core.Environment{OS: tc.os, Idiom: core.IdiomDesktop, HardwareKeyboard: true}
				a, app, _ := newComposerMotionTestApp(t, env)
				spy := &sendKeySpy{calls: make(chan sendKeyCall, 2)}
				serviceFor(a).ComposerAPI = spy
				a.setSendKey(config.SendKeyCtrlEnter)
				app.Advance(0)

				app.Type(composerEditorSel, "你好")
				app.Compose(composerEditorTextbox, "ma")
				app.Key(tc.key)
				spy.assertNone(t, app)

				app.Commit(composerEditorTextbox, "吗")
				app.Key(tc.key)
				if got := spy.next(t); got.text != "你好吗" || got.formatted != tc.formatted {
					t.Fatalf("%s sent %q formatted=%v, want 你好吗 formatted=%v", tc.key, got.text, got.formatted, tc.formatted)
				}
				spy.assertNone(t, app)
			})
		})
	}
}
