// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/matrix"
)

func TestUserDetailsFullScreenOnPhone(t *testing.T) {
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone, Locale: "en-US"}
	a, app := newMobileFullScreenTestApp(t, env, 390, 844, nil)
	openTestUserDetails(a, app, &matrix.UserDetails{UserID: "@bob:example.org", DisplayName: "Bob", InRoom: true})
	settleMobileFullScreenDialog(t, app)

	frame := app.Find("role:dialog >> role:dialog").WindowFrame()
	if frame != (core.Bounds{Size: core.Size{Width: 390, Height: 844}}) {
		t.Fatalf("user profile frame = %+v, want full phone window", frame)
	}
	app.Find(`role:dialog >> label:"Close"`)
	app.Back()
	app.Settle()
	if got := a.userDetailsID.Get(); got != "" {
		t.Fatalf("user profile stayed open for %q after Back", got)
	}
}

func TestUserDetailsProfileName(t *testing.T) {
	const uid = "@bob:example.org"
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), loggedInStoreForI18nTest())
	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680))
	a.userDetailsData.Set(&matrix.UserDetails{UserID: uid, DisplayName: "Bob (" + uid + ")", InRoom: true})
	a.userDetailsID.Set(uid)
	app.Advance(0)
	requireTexts(t, app, "Bob", uid)
	idsWithName := len(app.Query("text:" + uid))

	a.userDetailsData.Set(&matrix.UserDetails{UserID: uid, DisplayName: uid, InRoom: true})
	app.Advance(0)
	requireTexts(t, app, uid)
	if got := len(app.Query("text:" + uid)); got != idsWithName {
		t.Fatalf("ID occurrences without a nickname = %d, with nickname = %d", got, idsWithName)
	}
}
