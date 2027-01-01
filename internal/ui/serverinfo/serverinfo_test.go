// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package serverinfo

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix"
	"crychic/internal/matrix/calls"
	"crychic/internal/matrix/conn"
)

type source struct{ title, body string }

func startPage(t *testing.T, fetch FetchFunc) (*View, *nsgotest.App, *[]source) {
	t.Helper()
	var v *View
	var opened []source
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v = New(cx, Host{
			Fetcher:          func() FetchFunc { return fetch },
			ConnectionStatus: func(string) conn.HomeserverTLSStatus { return conn.HomeserverTLSVerified },
			ErrorText:        func(err error) string { return "failed: " + err.Error() },
			Toast:            func(string) {},
			OpenSource:       func(title, body string) { opened = append(opened, source{title, body}) },
			UserPill:         func(_ *core.Scope, user id.UserID) core.Node { return core.Text{Content: string(user)} },
		})
		return core.Scroll{Style: core.Style{FlexGrow: 1}, Children: []core.Node{v.Page(cx)}}
	}, nsgotest.Size(600, 2400), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	return v, app, &opened
}

func refresh(t *testing.T, v *View, app *nsgotest.App) {
	t.Helper()
	v.Refresh()
	for deadline := time.Now().Add(10 * time.Second); v.loading.GetUntracked(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("refresh did not finish")
		}
		app.Advance(0)
	}
	app.Settle()
}

func requireTexts(t *testing.T, app *nsgotest.App, want ...string) {
	t.Helper()
	texts := app.Texts()
	for _, w := range want {
		if !slices.Contains(texts, w) {
			t.Fatalf("expected %q in texts %v", w, texts)
		}
	}
}

func TestFindingsOpenTheirSourceAndClear(t *testing.T) {
	const versions = "{\n  \"versions\": [\"v1.12\"]\n}"
	healthy := false
	v, app, opened := startPage(t, func(context.Context, string) (matrix.ServerInfo, error) {
		info := matrix.ServerInfo{
			ServerName:    "example.org",
			HomeserverURL: "https://matrix.example.org",
			Versions:      &matrix.ServerVersions{},
			RTC:           matrix.ServerRTC{Support: calls.RTCSupport{Missing: []calls.RTCFeature{calls.RTCFeatureMatrixRTC}}},
			Endpoints:     []matrix.ServerEndpoint{{Path: "/_matrix/client/versions", Status: 200, Body: versions}},
		}
		if healthy {
			info.Versions.SlidingSync = true
			info.RTC = matrix.ServerRTC{Support: calls.RTCSupport{API: calls.RTCStable}}
		}
		return info, nil
	})

	refresh(t, v, app)
	requireTexts(t, app, "Possible Issues", "Calls unavailable", "The server does not offer call signaling", "Slower sync")
	app.Press("text:Calls unavailable")
	app.Settle()
	if want := []source{{"/_matrix/client/versions", versions}}; !slices.Equal(*opened, want) {
		t.Fatalf("opened sources = %q, want %q", *opened, want)
	}

	healthy = true
	refresh(t, v, app)
	if slices.Contains(app.Texts(), "Possible Issues") {
		t.Fatal("findings stayed after the server recovered")
	}
}

func TestUnknownParts(t *testing.T) {
	v, app, _ := startPage(t, func(context.Context, string) (matrix.ServerInfo, error) {
		return matrix.ServerInfo{ServerName: "example.org", HomeserverURL: "https://matrix.example.org"}, nil
	})
	refresh(t, v, app)

	// Federation address, software, identity server, spec versions,
	// features, default room version, stable room versions, upload limit,
	// four permissions, forget-on-leave, three call features, sign-in methods and contacts.
	if got := len(app.Query("text:Unknown")); got != 18 {
		t.Fatalf("Unknown values = %d, want 18; texts %v", got, app.Texts())
	}
	if got := len(app.Query("text:Manage Account")); got != 0 {
		t.Fatalf("Manage Account rows = %d, want 0", got)
	}
}

func TestResetDropsTheRunningFetch(t *testing.T) {
	gate := make(chan struct{})
	v, app, _ := startPage(t, func(_ context.Context, serverName string) (matrix.ServerInfo, error) {
		if serverName == "slow.example" {
			<-gate
			return matrix.ServerInfo{ServerName: serverName, Remote: true}, nil
		}
		return matrix.ServerInfo{}, errors.New("unreachable")
	})
	v.Reset("slow.example")
	v.Refresh()
	v.Reset("down.example")
	refresh(t, v, app)
	close(gate)
	for range 20 {
		time.Sleep(time.Millisecond)
		app.Advance(0)
	}
	requireTexts(t, app, "failed: unreachable")
	if slices.Contains(app.Texts(), "slow.example") {
		t.Fatal("a fetch for the previous server replaced the page")
	}
}
