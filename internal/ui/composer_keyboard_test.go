// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

func TestAndroidComposerSuggestionsFollowKeyboard(t *testing.T) {
	t.Parallel()
	const height = 720
	const room id.RoomID = "!lobby:example.org"
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US", SafeArea: core.Edges{Top: 32, Bottom: 24}}
	a, app := newMobileFullScreenTestApp(t, env, 360, height, func(s *state.Store) {
		s.Account.UserID = "@alice:example.org"
		s.Rooms[room] = &state.Room{ID: room, Name: "Lobby", HistoryStart: state.HistoryReached}
		s.Members[room] = []state.Member{{UserID: "@bob:example.org", DisplayName: "Bob"}}
	})
	a.selectRoom(room)
	app.Settle()
	app.Type(composerEditorSel, "@b")
	for _, keyboard := range []core.Points{0, 100, 300, 350, 0} {
		env.KeyboardHeight = keyboard
		app.SetEnvironment(env)
		app.Settle()
		editor := app.Find(composerEditorSel).WindowFrame()
		popup := app.Find("id:composer-suggest-popup").WindowFrame()
		if popup.Origin.Y < env.SafeArea.Top || popup.Origin.Y+popup.Size.Height > editor.Origin.Y || editor.Origin.Y+editor.Size.Height > height-keyboard {
			t.Errorf("keyboard=%v editor=%v popup=%v", keyboard, editor, popup)
		}
	}
}
