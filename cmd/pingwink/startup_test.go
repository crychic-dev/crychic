// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/liustack/sqlite"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/rs/zerolog"
	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/util/dbutil"
	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/config"
	"pingwink/internal/ui/app"
)

func localProfile(t *testing.T) config.Dirs {
	t.Helper()
	t.Setenv("PINGWINK_ROOT", t.TempDir())
	dirs, err := config.ResolveDirs("")
	if err != nil {
		t.Fatal(err)
	}
	return dirs
}

func seedProfile(t *testing.T, dirs config.Dirs) {
	t.Helper()
	seedDesktop(t, dirs, nil)
}

func seedDesktop(t *testing.T, dirs config.Dirs, profile func(*http.Request) bool) {
	t.Helper()
	// The restored workspace fixtures have a sync token but no signing
	// keys. Omit the client's required v1.1 to model unavailable startup
	// negotiation, not successful online verification.
	seedSession(t, dirs, profile, func() string { return `{"versions":["v1.11"]}` })
}

func seedSession(t *testing.T, dirs config.Dirs, profile func(*http.Request) bool, versions func() string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		response := "{}"
		switch {
		case profile != nil && profile(r):
		case profile != nil && strings.HasSuffix(r.URL.Path, "/capabilities"):
			response = `{"capabilities":{"m.profile_fields":{"enabled":true,"allowed":["displayname","m.tz"]}}}`
		case r.URL.Path == "/_matrix/client/v1/media/thumbnail/test/garden":
			q := r.URL.Query()
			if q.Get("method") != "crop" || q.Get("width") != q.Get("height") || q.Get("width") != "30" && q.Get("width") != "42" || r.Header.Get("Authorization") != "Bearer synthetic" {
				t.Error("unexpected thumbnail size, crop or authorization")
			}
			w.Header().Set("Content-Type", "image/png")
			img := image.NewRGBA(image.Rect(0, 0, 42, 42))
			for y := range 42 {
				for x := range 42 {
					c := color.RGBA{R: 54, G: 112, B: 85, A: 255}
					if (x-21)*(x-21)+(y-21)*(y-21) < 68 {
						c = color.RGBA{R: 244, G: 218, B: 131, A: 255}
					}
					img.SetRGBA(x, y, c)
				}
			}
			if err := png.Encode(w, img); err != nil {
				t.Error(err)
			}
			return
		case r.URL.Path == "/_matrix/client/v1/media/config" || r.URL.Path == "/_matrix/media/v3/config":
			response = `{"m.upload.size":1048576}`
		case strings.Contains(r.URL.Path, "/media/"):
			t.Errorf("unrequested media: %s", r.URL.Path)
		case strings.HasSuffix(r.URL.Path, "/versions"):
			response = versions()
		case strings.HasSuffix(r.URL.Path, "/capabilities"):
			response = `{"capabilities":{}}`
		case strings.HasSuffix(r.URL.Path, "/sync"):
			<-r.Context().Done()
			return
		case strings.Contains(r.URL.Path, "/send/"), strings.Contains(r.URL.Path, "/receipt/"), strings.Contains(r.URL.Path, "/read_markers"):
			t.Errorf("unexpected write to %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	// A fresh post-logout database already has the search triggers. The
	// fixture has no CJK runs, so its supplemental search text is empty.
	plain := sqlite.WithFunction("pingwink_search_text", 1, func([]driver.Value) (driver.Value, error) { return "", nil }, sqlite.Deterministic, sqlite.Innocuous)
	raw, err := sqlite.Open("file:"+filepath.Join(dirs.Data, "matrix.db")+"?_pragma=foreign_keys(ON)", plain)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	db, err := dbutil.NewWithDB(raw, "sqlite3")
	if err != nil {
		t.Fatal(err)
	}
	data := database.New(db)
	ctx := t.Context()
	if err = data.Upgrade(ctx); err != nil {
		t.Fatal(err)
	}
	account := &database.Account{UserID: "@alice:test", DeviceID: "DEVICE", AccessToken: "synthetic", HomeserverURL: server.URL, NextBatch: "restored"}
	if err = data.Account.Put(ctx, account); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Garden", "Studio"} {
		room := id.RoomID("!" + strings.ToLower(name) + ":test")
		if err = data.Room.CreateRow(ctx, room); err != nil {
			t.Fatal(err)
		}
		if _, err = raw.ExecContext(ctx, "UPDATE room SET room_type='', name=?, sorting_timestamp=? WHERE room_id=?", name, 1700000000000-i*1000, room); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err = raw.ExecContext(ctx, "UPDATE room SET avatar='mxc://test/garden', explicit_avatar=1 WHERE room_id=?", room); err != nil {
				t.Fatal(err)
			}
		}
		for j, body := range []string{"Welcome to " + name, "Good morning"} {
			sender := id.UserID("@bob:test")
			if j == 1 {
				sender = account.UserID
			}
			content, _ := json.Marshal(map[string]string{"msgtype": "m.text", "body": body})
			evt := &database.Event{RoomID: room, ID: id.EventID("$" + name + string(rune('a'+j))), Sender: sender, Type: "m.room.message", Timestamp: jsontime.UM(time.Unix(1700000000+int64(j), 0)), Content: content, Unsigned: json.RawMessage("{}")}
			row, err := data.Event.Upsert(ctx, evt)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = raw.ExecContext(ctx, "INSERT INTO timeline(room_id,event_rowid) VALUES (?,?)", room, row); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func launch(t *testing.T, dirs config.Dirs) (*nsgotest.App, *config.PrefsStore) {
	t.Helper()
	prefs := config.NewPrefsStore(dirs.Config, config.LoadPreferences(dirs.Config))
	resources := &startup{dirs: dirs, prefs: prefs, log: zerolog.Nop()}
	t.Cleanup(func() { resources.close(); prefs.Flush() })
	window := app.Window{Preferences: prefs, Open: resources.open}
	client := nsgotest.StartApp(t, func(cx *core.Scope) { nsgo.SetMainView(cx, window.Root) }, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}), nsgotest.Size(1040, 680), nsgotest.Locale("en"))
	return client, prefs
}

func TestStartupVerificationOrder(t *testing.T) {
	dirs := localProfile(t)
	var versions, capabilities atomic.Int32
	var answered atomic.Bool
	started, release := make(chan struct{}), make(chan struct{})
	seedSession(t, dirs, func(r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/capabilities") {
			if !answered.Load() {
				t.Error("capability discovery preceded version negotiation")
			}
			capabilities.Add(1)
		}
		return false
	}, func() string {
		if versions.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
		case <-t.Context().Done():
		}
		answered.Store(true)
		return `{"versions":["v1.1","v1.11"]}`
	})
	ui, _ := launch(t, dirs)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("version check did not start")
	}
	ui.WaitFor("id:room-browser", 5*time.Second)
	ui.Find("id:no-room")
	if capabilities.Load() != 0 {
		t.Fatal("capability request during startup")
	}
	close(release)
	ui.WaitFor("id:recovery", 5*time.Second)
	ui.WaitUntil(5*time.Second, func() bool { return capabilities.Load() != 0 })
	if versions.Load() != 1 || capabilities.Load() != 1 || ui.Exists("id:room-browser") || ui.Exists("id:composer") {
		t.Fatalf("verification did not replace cached workspace cleanly: versions=%d capabilities=%d", versions.Load(), capabilities.Load())
	}
}

func TestLocalDesktop(t *testing.T) {
	dirs := localProfile(t)
	seedProfile(t, dirs)
	client, _ := launch(t, dirs)
	client.WaitFor("id:room-browser", 5*time.Second)
	client.WaitFor("id:rooms >> id:portrait-image", 5*time.Second)
	if client.Exists("id:composer") {
		t.Fatal("opened a room without a request")
	}
	client.Press("role:button /Garden/")
	client.WaitFor("id:history >> text:Welcome to Garden", 5*time.Second)
	client.Find("id:history >> text:Good morning")
	client.Type("id:composer", "held 🌱")
	field := client.Find("id:composer").ID
	client.Resize(360, 680)
	client.Resize(1040, 700)
	client.Find("id:room-browser")
	client.WaitFor("id:rooms >> id:portrait-image", 5*time.Second)
	if got := client.Find("id:composer"); got.ID != field || got.Text != "held 🌱" {
		t.Fatalf("lost editor: %d %q", got.ID, got.Text)
	}
	client.Resize(360, 680)
	client.Press("id:back")
	client.Press("role:button /Studio/")
	client.WaitFor("id:history >> text:Welcome to Studio", 5*time.Second)
	if client.Find("id:composer").Text != "" {
		t.Fatal("draft crossed rooms")
	}
	client.Press("id:back")
	client.Press("role:button /Garden/")
	if client.Find("id:composer").Text != "held 🌱" {
		t.Fatal("draft lost on return")
	}
}

// Keep the graph idle through logout and reloading an identical user and
// device. One coalesced revision must still replace the authenticated tree.
func TestDesktopGeneration(t *testing.T) {
	dirs := localProfile(t)
	seedProfile(t, dirs)
	prefs := config.NewPrefsStore(dirs.Config, config.DefaultPreferences())
	resources := &startup{dirs: dirs, prefs: prefs, log: zerolog.Nop()}
	conn, err := resources.load(t.Context(), func() {})
	if err != nil {
		resources.close()
		t.Fatal(err)
	}
	t.Cleanup(resources.close)
	var notify func()
	w := app.Window{Preferences: prefs, Open: func(_ context.Context, next func(), ready func(*app.Connection)) {
		notify = next
		ready(conn)
	}}
	ui := nsgotest.Start(t, w.Root, nsgotest.Size(1040, 680), nsgotest.Locale("en"))
	ui.WaitFor("id:portrait-image", 5*time.Second)
	ui.Press("role:button /Garden/")
	ui.Type("id:composer", "first")
	editor := ui.Find("id:composer").ID
	old := conn.Service.CurrentSignIn()
	notify()
	ui.Settle()
	if ui.Find("id:composer").ID != editor {
		t.Fatal("sync replaced editor")
	}
	if err := conn.Service.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if old.Current() || old.Context().Err() == nil {
		t.Fatal("authority not revoked before observation")
	}
	seedProfile(t, dirs)
	if err := conn.Service.LoadLocal(t.Context()); err != nil {
		t.Fatal(err)
	}
	next := conn.Service.CurrentSignIn()
	if next == nil || next == old || next.UserID() != old.UserID() {
		t.Fatal("missing replacement")
	}
	notify()
	ui.Settle()
	ui.Find("id:no-room")
	ui.WaitFor("id:portrait-image", 5*time.Second)
	if old.PeekAvatar("mxc://test/garden", 30) != nil {
		t.Fatal("old observer followed replacement cache")
	}
	ui.Press("role:button /Garden/")
	if f := ui.Find("id:composer"); f.ID == editor || f.Text != "" {
		t.Fatal("cross-generation draft")
	}
}

func TestDamagedLocalKey(t *testing.T) {
	dirs := localProfile(t)
	path := filepath.Join(dirs.Data, "pickle.key")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	client, _ := launch(t, dirs)
	client.WaitFor("id:retry-start", 5*time.Second)
	if got, err := os.ReadFile(path); err != nil || string(got) != "broken" {
		t.Fatal("overwrote damaged data")
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("0", 64)), 0600); err != nil {
		t.Fatal(err)
	}
	client.Press("id:retry-start")
	client.WaitFor("id:server", 5*time.Second)
}
