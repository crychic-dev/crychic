// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/msc"
	"crychic/internal/state"
)

func TestSpoilerGalleryRoomSession(t *testing.T) {
	t.Parallel()
	a, app, msg := galleryTestApp(t, true, 0, 3, 4)
	if len(app.QueryMounted("label:Reveal spoiler")) != 3 || app.Exists("text:audio.ogg") {
		t.Fatal("expected two masked images and masked audio")
	}
	app.Press("label:Reveal spoiler >> nth=0")
	app.Settle()
	if a.lightbox.Get() != nil || a.mediaShown(msg) || len(app.QueryMounted("label:View image")) != 1 || len(app.QueryMounted("label:Reveal spoiler")) != 2 {
		t.Fatal("reveal opened the viewer, persisted, or affected a sibling")
	}
	app.Press("label:View image")
	if target := a.lightbox.Get(); target == nil || len(target.Gallery) != 2 || target.Gallery[1].MXC == msg.Gallery[3].MXC {
		t.Fatal("viewer exposed a hidden gallery item")
	}
	a.lightbox.Set(nil)
	app.Settle()
	app.Press("label:Reveal spoiler >> nth=1")
	app.Settle()
	if !app.Exists("text:audio.ogg") {
		t.Fatal("first press should expose the audio controls")
	}
	a.selectedRoom.Set("")
	app.Settle()
	a.selectedRoom.Set(msg.RoomID)
	app.Settle()
	if !a.spoilerHidden(attachment{msg, 0}) || !a.spoilerHidden(attachment{msg, 4}) {
		t.Fatal("re-entering the room kept a spoiler open")
	}
}

func TestSpoilerAttachmentPane(t *testing.T) {
	t.Parallel()
	a, app, _ := galleryTestApp(t, false, 0, 1)
	a.toggleRightPane("attachments")
	waitUntil(t, app, "both surfaces masked", func() bool { return len(app.QueryMounted("label:Reveal spoiler")) == 4 })
	app.Press("label:Reveal spoiler >> nth=0")
	waitUntil(t, app, "one item across both surfaces", func() bool { return len(app.QueryMounted("label:Reveal spoiler")) == 2 })
	if a.lightbox.Get() != nil {
		t.Fatal("opened viewer on reveal")
	}
}

func TestSpoilerComposer(t *testing.T) {
	t.Parallel()
	a, app, rec, target := newGalleryComposer(t)
	for _, name := range []string{"first.png", "second.png"} {
		u := addReadyFile(a, target, name)
		u.IsImage = true
		u.MIME = "image/png"
		u.Uploaded.Content.MsgType = "m.image"
		a.uploads.Set(u)
	}
	app.Settle()
	app.Press("label:Send as gallery")
	app.Press("label:Mark as spoiler >> nth=1")
	app.Settle()
	app.Press("label:Remove spoiler")
	app.Settle()
	app.Press("label:Mark as spoiler >> nth=0")
	app.Settle()
	app.Press("label:Send message")
	sent := rec.next(t)
	rec.results <- nil
	key := msc.MediaSpoiler.Writes()[0]
	if len(sent.gallery.Items) != 2 || sent.gallery.Items[0].Extra[key] != true || sent.gallery.Items[1].Extra[key] != nil {
		t.Fatal("composer lost per-item flag")
	}
}

func TestSpoilerThumbnail(t *testing.T) {
	t.Parallel()
	fallback := core.RGB(0x123456)
	if spoilerTint("000000", fallback) != core.RGB(0) || spoilerTint("short", fallback) != fallback || spoilerTint("00~~~~", fallback) != fallback {
		t.Fatal("invalid BlurHash fallback")
	}
	m := &state.Message{MsgType: "m.image", MediaMXC: "mxc://ex/file", MediaSpoiler: state.MediaSpoiler{Marked: true}}
	if !mxmedia.MessageMediaRef(m, 512).Pixels {
		t.Fatal("expected a decoded thumbnail for the veil")
	}
}
