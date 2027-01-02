// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/state"
	"crychic/internal/ui/lightbox"
)

func TestMediaFormatName(t *testing.T) {
	t.Parallel()
	cases := []struct{ mime, name, want string }{
		{"image/jpeg", "", "JPEG"},
		{"image/png; charset=binary", "", "PNG"},
		{"image/svg+xml", "", "SVG"},
		{"image/webp", "a.webp", "WEBP"},
		{"image/x-icon", "", "ICO"},
		{"image/vnd.microsoft.icon", "", "ICO"},
		{"video/quicktime", "", "MOV"},
		{"video/x-matroska", "", "MKV"},
		{"application/octet-stream", "photo.JPG", "JPEG"},
		{"", "clip.mp4", "MP4"},
		{"", "README", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		if got := mediaFormatName(c.mime, c.name); got != c.want {
			t.Errorf("mediaFormatName(%q, %q) = %q, want %q", c.mime, c.name, got, c.want)
		}
	}
}

func TestLightboxMediaDetails(t *testing.T) {
	t.Parallel()
	if !lightboxMediaDetails(nil).empty() {
		t.Fatal("nil target has details")
	}
	if !lightboxMediaDetails(&lightbox.Target{Filename: "a"}).empty() {
		t.Fatal("a bare file name counts as details")
	}
	d := lightboxMediaDetails(&lightbox.Target{Filename: " cat.png ", MIME: "image/png", Size: 2048, Width: 640, Height: 480})
	if d.Name != "cat.png" || d.Size != 2048 || d.Format != "PNG" || formatPixelDimensions(d.Width, d.Height) != "640 × 480" {
		t.Fatalf("details = %+v", d)
	}
	if d := lightboxMediaDetails(&lightbox.Target{Data: make([]byte, 1500)}); d.Size != 1500 {
		t.Fatalf("in-memory size = %d, want 1500", d.Size)
	}
	if got := formatPixelDimensions(0, 10); got != "" {
		t.Fatalf("unknown dimensions = %q", got)
	}
}

func mediaSizeTestMessage(eventID id.EventID, mutate func(*state.Message)) *state.Message {
	m := &state.Message{
		EventID: eventID, Sender: "@alice:example.org", SenderName: "Alice",
		Timestamp: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC),
		MsgType:   string(event.MsgImage), MediaMXC: "mxc://example.org/image", MediaWidth: 800, MediaHeight: 600,
		MediaMime: "image/jpeg", MediaSize: 3 * 1024 * 1024, Body: "photo.jpg", MediaFilename: "photo.jpg",
	}
	if mutate != nil {
		mutate(m)
	}
	return m
}

func TestInlineImageShowsSizeUntilLoaded(t *testing.T) {
	t.Parallel()
	_, app := newReadReceiptsLayoutApp(t, 900, mediaSizeTestMessage("$img", nil))
	if !app.Exists(`id:message-media >> id:message-media-size >> text:"3.0 MB"`) {
		t.Fatalf("size badge missing on a picture still loading; texts = %v", app.Texts())
	}
}

func TestInlineMediaSizeBadgeSkipped(t *testing.T) {
	t.Parallel()
	cases := map[string]func(*state.Message){
		"sticker":      func(m *state.Message) { m.IsSticker = true; m.MsgType = string(event.MsgImage) },
		"unknown size": func(m *state.Message) { m.MediaSize = 0 },
		"tiny box":     func(m *state.Message) { m.MediaWidth, m.MediaHeight = 400, 40 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			_, app := newReadReceiptsLayoutApp(t, 900, mediaSizeTestMessage("$img", mutate))
			if app.Exists("id:message-media-size") {
				t.Fatal("size badge shown")
			}
		})
	}
}

func TestLightboxDetailsPopover(t *testing.T) {
	t.Parallel()
	a, app, msg := newLightboxFullscreenApp(t, core.Environment{OS: core.OSLinux})
	msg.MediaFilename = "sunset.jpg"
	msg.MediaMime = "image/jpeg"
	msg.MediaSize = 1536 * 1024
	msg.MediaWidth, msg.MediaHeight = 4032, 3024
	a.lightbox.Set(lightboxTargetFromMessage(msg))
	app.Advance(time.Second)

	app.Press("id:lightbox-details")
	app.Advance(time.Second)
	for _, want := range []string{"Image details", "sunset.jpg", "File size", "1.5 MB", "Resolution", "4032 × 3024", "Format", "JPEG"} {
		if !app.Exists(`id:lightbox-details-popover >> text:"` + want + `"`) {
			t.Fatalf("details popover lacks %q; texts = %v", want, app.Texts())
		}
	}
}

func TestLightboxDetailsHiddenWithoutMetadata(t *testing.T) {
	t.Parallel()
	a, app, msg := newLightboxFullscreenApp(t, core.Environment{OS: core.OSLinux})
	a.lightbox.Set(lightboxTargetFromMessage(msg))
	app.Advance(time.Second)
	if app.Exists("id:lightbox-details") {
		t.Fatal("details button shown with nothing to list")
	}
}

func TestNarrowLightboxMovesActionsIntoOverflowMenu(t *testing.T) {
	t.Parallel()
	a, app, msg := newLightboxFullscreenApp(t, core.Environment{OS: core.OSLinux})
	app.Resize(600, 760) // layoutNarrow
	msg.MediaFilename = "sunset.jpg"
	msg.MediaMime = "image/jpeg"
	msg.MediaSize = 1536 * 1024
	msg.MediaWidth, msg.MediaHeight = 4032, 3024
	a.lightbox.Set(lightboxTargetFromMessage(msg))
	app.Advance(time.Second)

	for _, sel := range []string{"id:lightbox-details", "id:lightbox-send-image", `label:"Copy Image"`, `label:"Save image"`} {
		if app.Exists(sel) {
			t.Fatalf("narrow lightbox header should fold %s into overflow menu", sel)
		}
	}
	app.Press("id:lightbox-more-menu")
	app.Advance(time.Second)

	if app.Exists(`label:"Share"`) {
		t.Fatal("desktop narrow lightbox overflow menu should not show mobile Share")
	}
	order := []string{`label:"Send image"`, `label:"Copy Image"`, `label:"Save image"`, `label:"Save As…"`, `label:"Image details"`}
	var lastY core.Points = -1
	for _, sel := range order {
		y := app.Find(sel).WindowFrame().Origin.Y
		if y <= lastY {
			t.Fatalf("menu item %s at y=%.1f is not below previous item y=%.1f", sel, y, lastY)
		}
		lastY = y
	}

	app.Press(`label:"Image details"`)
	app.Advance(time.Second)
	for _, want := range []string{"sunset.jpg", "File size", "1.5 MB", "Resolution", "4032 × 3024", "Format", "JPEG"} {
		if !app.Exists(`id:lightbox-details-dialog >> text:"` + want + `"`) {
			t.Fatalf("details dialog lacks %q; texts = %v", want, app.Texts())
		}
	}
}

func TestHiddenImageShowsSize(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!hidden-size:example.org")
	st := state.NewStore()
	img := mediaSizeTestMessage("$img", func(m *state.Message) { m.RoomID = rid; m.MediaSize = 512 * 1024 })
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@test:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Test Room"}
		s.Timelines[rid] = []*state.Message{img}
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	serviceFor(a).MediaPreviewAPI = &fakeMediaPreview{notify: a.NotifyStateChanged}
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(1100, 760))
	app.Settle()

	if !app.Exists(`label:"Show media" >> id:message-media-size >> text:"512.0 KB"`) {
		t.Fatalf("hidden picture lacks its size; texts = %v", app.Texts())
	}
}
