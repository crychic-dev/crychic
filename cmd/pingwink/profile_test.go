// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Exercise the real Window, account adapter, service and serializer against
// a loopback homeserver. A status write cannot release a different field.
func TestDesktopProfile(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(map[bool]string{true: "compact", false: "wide"}[compact], func(t *testing.T) {
			dirs := localProfile(t)
			type request struct{ method, key, value string }
			writes := make(chan request, 8)
			release := make(chan struct{})
			seedDesktop(t, dirs, func(r *http.Request) bool {
				if r.Method != http.MethodPut && r.Method != http.MethodDelete {
					return false
				}
				const root = "/_matrix/client/v3/"
				var key string
				switch r.URL.Path {
				case root + "presence/@alice:test/status":
					key = "status_msg"
				case root + "profile/@alice:test/displayname":
					key = "displayname"
				case root + "profile/@alice:test/m.tz":
					key = "m.tz"
				default:
					if strings.Contains(r.URL.Path, "/profile/") || strings.Contains(r.URL.Path, "/presence/") {
						t.Error("wrong account or field")
					}
					return false
				}
				var body map[string]string
				if r.Method == http.MethodPut {
					if json.NewDecoder(r.Body).Decode(&body) != nil {
						t.Error("invalid profile body")
					}
					if key == "status_msg" && body[key] == "" {
						return true
					}
					if key == "status_msg" && (len(body) != 2 || body["presence"] == "") || key != "status_msg" && len(body) != 1 {
						t.Error("unrelated fields")
					}
				}
				if r.Header.Get("Authorization") != "Bearer synthetic" {
					t.Error("wrong authenticated generation")
				}
				select {
				case writes <- request{r.Method, key, body[key]}:
				case <-r.Context().Done():
					return true
				}
				if key == "status_msg" {
					select {
					case <-release:
					case <-t.Context().Done():
					case <-r.Context().Done():
					}
				}
				return true
			})
			ui, _ := launch(t, dirs)
			ui.WaitFor("id:room-browser", 5*time.Second)
			if compact {
				ui.Resize(480, 820)
			}
			open := func() {
				ui.Press("id:account-settings")
				if compact {
					ui.Press("id:settings-profile")
				}
			}
			open()
			const zone = "id:profile-zone"
			const status = "id:profile-status"
			ui.WaitUntil(4*time.Second, func() bool { return !ui.Find(zone).Input.Disabled })
			expect := func(want request) {
				t.Helper()
				select {
				case got := <-writes:
					if got != want {
						t.Fatalf("got %+v want %+v", got, want)
					}
				case <-time.After(2 * time.Second):
					t.Fatalf("missing %s request", want.key)
				}
			}
			ui.Type(status, " A ")
			ui.Type(zone, "Not/Valid")
			ui.Submit(zone)
			ui.Press("id:name-edit")
			ui.Press("id:name-cancel")
			if ui.Find(status).Text != " A " || !ui.Find(zone).Props.Invalid || len(writes) != 0 {
				t.Fatal("edit crossed field boundary")
			}
			ui.Submit(status)
			expect(request{"PUT", "status_msg", "A"})
			ui.Clear(status)
			ui.Type(status, "B")
			ui.Clear(zone)
			ui.Type(zone, "UTC")
			ui.Submit(zone)
			expect(request{"PUT", "m.tz", "UTC"})
			ui.WaitUntil(time.Second, func() bool { return !ui.Find(zone + "-save").Props.Busy })
			if !ui.Find(status + "-save").Props.Busy {
				t.Fatal("zone released presence")
			}
			ui.Clear(zone)
			ui.Submit(zone)
			expect(request{"DELETE", "m.tz", ""})
			ui.WaitUntil(time.Second, func() bool { return !ui.Find(zone + "-save").Props.Busy })
			ui.Press("id:name-edit")
			ui.Clear("id:profile-name")
			ui.Type("id:profile-name", "Alice")
			ui.Submit("id:profile-name")
			expect(request{"PUT", "displayname", "Alice"})
			ui.WaitFor("id:name-edit", time.Second)
			close(release)
			ui.WaitUntil(time.Second, func() bool { return !ui.Find(status + "-save").Props.Busy })
			if ui.Find(status).Text != "B" || ui.Find(status+"-save").Props.Disabled {
				t.Fatal("late success consumed B")
			}
			ui.Press("id:settings-close")
			ui.Press("id:discard")
			open()
			if ui.Find(status).Text != "A" || ui.Find(zone).Text != "" || len(writes) != 0 {
				t.Fatal("wrong saved profile")
			}
			ui.Find("text:Alice")
		})
	}
}
