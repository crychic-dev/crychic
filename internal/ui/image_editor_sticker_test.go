// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/matrix/media"
	"crychic/internal/state"
)

func TestImageEditorStickerPackExport(t *testing.T) {
	t.Parallel()
	palette := color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}}
	first := image.NewPaletted(image.Rect(0, 0, 16, 8), palette)
	second := image.NewPaletted(first.Rect, palette)
	for i := range second.Pix {
		second.Pix[i] = 1
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/missing") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/gif")
		_, _ = w.Write(data.Bytes())
	}))
	defer srv.Close()
	a, app := startLayerEditor(t)
	mgr := media.New(testMediaSession(srv.URL), nil)
	serviceFor(a).MediaFn = func() backend.Media { return mgr }
	serviceFor(a).GetStickerPacksFn = withoutContext(func(room id.RoomID) []state.CustomEmojiPack {
		if room != "!photo:example.org" {
			return nil
		}
		return []state.CustomEmojiPack{{
			ID: "room:cats", Name: "Cats", RoomID: room, StateKey: "cats",
			Emojis: []state.CustomEmoji{
				{Shortcode: "wave", Body: "Wave", URL: "mxc://example.org/wave", MIME: "image/gif"},
				{Shortcode: "missing", Body: "Missing", URL: "mxc://example.org/missing", MIME: "image/gif"},
			},
		}}
	})
	app.Press("label:Sticker")
	app.Find("text:Cats")
	app.Press("label:Sticker Missing")
	app.WaitFor("text:Can't show this picture", 2*time.Second)
	if app.Exists("id:image-editor-layers") {
		t.Fatal("failed download added a layer")
	}
	app.Press("label:Sticker Wave")
	app.WaitFor("id:image-editor-layers", 2*time.Second)
	app.Advance(time.Second)
	app.Press("label:Rotate left")
	app.Press("label:Shrink")
	app.Press("label:Undo")
	app.Press("text:Done")
	target := a.lightbox.Get()
	if target.MIME != "image/png" {
		t.Fatalf("expected static PNG, got %s", target.MIME)
	}
	img, err := png.Decode(bytes.NewReader(target.Data))
	if err != nil {
		t.Fatal(err)
	}
	if r, _, b, a := img.At(200, 150).RGBA(); r != 65535 || b != 0 || a != 65535 {
		t.Fatalf("expected red first frame, got %v", img.At(200, 150))
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("sticker covered the entire image")
	}
}

func TestImageEditorStickerSVG(t *testing.T) {
	t.Parallel()
	pixels, err := decodeEditorSticker([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="16"><rect width="32" height="16" fill="currentColor"/></svg>`), core.RGB(0x00ff00))
	if err != nil {
		t.Fatal(err)
	}
	if pixels.Rect.Dx() != 2*pixels.Rect.Dy() {
		t.Fatal(pixels.Rect)
	}
	if r, g, b, a := pixels.At(1, 1).RGBA(); r != 0 || g != 65535 || b != 0 || a != 65535 {
		t.Fatalf("SVG currentColor: %v", pixels.At(1, 1))
	}
	if _, err := decodeEditorSticker([]byte("bad sticker"), core.Transparent); err == nil {
		t.Fatal("malformed sticker accepted")
	}
}
