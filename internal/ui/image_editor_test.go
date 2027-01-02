// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/ui/lightbox"
)

func TestLocalUploadPreviewAndEditor(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!imgedit:example.org")
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@me:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "PhotoRoom"}
	})

	// Create a real 40x20 PNG on disk.
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	pngBytes, err := encodeTestPNG(t, img)
	if err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(t.TempDir(), "sample.png")
	if err := os.WriteFile(imgPath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680))
	app.Advance(0)

	a.enqueueDroppedURIs(nil, composerTarget{Room: rid}, []string{"file://" + imgPath})
	app.Advance(0)

	// Clicking the local upload chip opens the shared image preview lightbox.
	app.Press("label:Preview sample.png")
	app.Advance(50 * time.Millisecond)
	lt := a.lightbox.Get()
	if lt == nil || lt.UploadID == 0 || lt.LocalPath != imgPath {
		t.Fatalf("expected lightbox open for local upload, got %+v", lt)
	}

	// Enter Edit mode, rotate right (40x20 -> 20x40), and click Done.
	app.WaitFor("label:Edit image", 2*time.Second)
	app.Press("label:Edit image")
	app.Advance(0)
	if len(app.Query("id:image-editor-toolbar")) != 1 {
		t.Fatalf("expected image-editor-toolbar to appear in Edit mode")
	}
	app.Press("label:Rotate right")
	app.Advance(0)
	app.Press("text:Done")
	app.Advance(0)

	// Verify the pending upload's updated file has rotated 20x40 dimensions.
	if a.uploads.Len() != 1 {
		t.Fatalf("expected 1 upload, got %d", a.uploads.Len())
	}
	editedPath := a.uploads.Items()[0].Path
	defer os.Remove(editedPath)

	mi, err := mxmedia.DecodeLocalMedia(editedPath, 0)
	if err != nil {
		t.Fatalf("decode edited image: %v", err)
	}
	decoded := mi.RGBA
	if decoded.Bounds().Dx() != 20 || decoded.Bounds().Dy() != 40 {
		t.Fatalf("expected rotated upload dimensions 20x40, got %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
}

func TestLightboxEditDoneRefreshesAndSendStagesToComposer(t *testing.T) {
	t.Parallel()
	rid := id.RoomID("!imgsend:example.org")
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@me:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "PhotoRoom"}
	})

	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	pngBytes, err := encodeTestPNG(t, img)
	if err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(t.TempDir(), "photo.png")
	if err := os.WriteFile(imgPath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680))
	app.Advance(0)

	// Open another user's photo in normal lightbox view.
	a.lightbox.Set(&lightbox.Target{
		LocalPath:  imgPath,
		Filename:   "photo.png",
		MIME:       "image/png",
		RoomID:     rid,
		EventID:    "$orig",
		SenderName: "Alice",
		Caption:    "Original caption",
	})
	app.Advance(0)

	// In normal view, Send icon sits after Save icon.
	saveBtn := app.Find("label:Save image").WindowFrame()
	sendBtn := app.Find("id:lightbox-send-image").WindowFrame()
	if sendBtn.Origin.X <= saveBtn.Origin.X {
		t.Fatalf("expected Send button %+v after Save button %+v", sendBtn, saveBtn)
	}

	// Edit mode rotates 40x20 -> 20x40; clicking Done refreshes the lightbox in
	// normal view, clears original message metadata, and keeps Save + Send visible.
	app.WaitFor("label:Edit image", 2*time.Second)
	app.Press("label:Edit image")
	app.Advance(0)
	if len(app.Query("id:lightbox-send-image")) != 0 {
		t.Fatal("expected Send button hidden while editing")
	}
	app.Press("label:Rotate right")
	app.Advance(0)
	app.Press("text:Done")
	app.Advance(0)

	if len(app.Query("id:image-editor-toolbar")) != 0 {
		t.Fatal("expected editor toolbar hidden after Done")
	}
	lt := a.lightbox.Get()
	if lt == nil || len(lt.Data) == 0 {
		t.Fatalf("expected lightbox refreshed with edited bytes, got %+v", lt)
	}
	if lt.EventID != "" || lt.SenderName != "" || lt.Caption != "" {
		t.Fatalf("expected original message metadata cleared after Done, got event=%q sender=%q caption=%q", lt.EventID, lt.SenderName, lt.Caption)
	}
	app.Find("label:Save image")
	app.Find("id:lightbox-send-image")

	// Clicking Send stages the edited 20x40 image in the composer and closes the lightbox.
	app.Press("id:lightbox-send-image")
	app.Advance(0)
	if a.lightbox.Get() != nil {
		t.Fatal("expected lightbox closed after clicking Send")
	}
	if a.uploads.Len() != 1 {
		t.Fatalf("expected 1 staged upload after Send, got %d", a.uploads.Len())
	}
	stagedPath := a.uploads.Items()[0].Path
	defer os.Remove(stagedPath)

	mi, err := mxmedia.DecodeLocalMedia(stagedPath, 0)
	if err != nil {
		t.Fatalf("decode staged image: %v", err)
	}
	if mi.RGBA.Bounds().Dx() != 20 || mi.RGBA.Bounds().Dy() != 40 {
		t.Fatalf("staged image dimensions = %dx%d, want 20x40", mi.RGBA.Bounds().Dx(), mi.RGBA.Bounds().Dy())
	}
}

func TestImageEditorBlurAndMosaic(t *testing.T) {
	t.Parallel()
	// 32x32 image: left half black, right half white.
	makeSplit := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				if x < 16 {
					img.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
				}
			}
		}
		return img
	}

	// Blur across the center seam (x=16, y=16): seam pixel becomes intermediate gray,
	// while far corner (0, 0) stays untouched black.
	blurImg := makeSplit()
	blurSrc := lightbox.CloneRGBA(blurImg)
	lightbox.DrawBlurSegment(blurImg, blurSrc, 12, 16, 20, 16, 6, 4)
	seam := blurImg.RGBAAt(16, 16)
	if seam.R == 0 || seam.R == 255 {
		t.Fatalf("expected blurred seam pixel to be intermediate gray, got %v", seam)
	}
	if corner := blurImg.RGBAAt(0, 0); corner != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("pixel outside blur brush modified: %v", corner)
	}

	// Mosaic across a 4x4 cell straddling the seam (x=14..17, y=12..15) with blockSize=4
	// produces uniform ~127 gray inside cell (3,3) if aligned on blockSize=4?
	// With blockSize=8, cell (1,1) is x=8..15 (black) and cell (2,1) is x=16..23 (white);
	// use a 1px checkerboard so every 4x4 mosaic cell averages to uniform ~127 gray.
	checker := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if (x+y)%2 == 0 {
				checker.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			} else {
				checker.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	mosaicSrc := lightbox.CloneRGBA(checker)
	cache := make(map[image.Point]color.RGBA)
	lightbox.DrawMosaicSegment(checker, mosaicSrc, 14, 14, 18, 14, 6, 4, cache)
	c0 := checker.RGBAAt(12, 12)
	c1 := checker.RGBAAt(13, 12)
	c2 := checker.RGBAAt(12, 13)
	if c0 != c1 || c0 != c2 || c0.R < 100 || c0.R > 155 {
		t.Fatalf("expected uniform mid-gray mosaic tile, got (%v, %v, %v)", c0, c1, c2)
	}
	if checker.RGBAAt(0, 0) != (color.RGBA{0, 0, 0, 255}) || checker.RGBAAt(1, 0) != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("pixels outside mosaic brush modified")
	}

	// UI toolbar test: Blur and Mosaic buttons appear, hide color swatches, and keep brush size buttons.
	rid := id.RoomID("!imgblur:example.org")
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@me:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "PhotoRoom"}
	})
	pngBytes, err := encodeTestPNG(t, makeSplit())
	if err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(t.TempDir(), "split.png")
	if err := os.WriteFile(imgPath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(960, 680))
	a.lightbox.Set(&lightbox.Target{LocalPath: imgPath, Filename: "split.png", MIME: "image/png", RoomID: rid})
	app.Advance(0)
	app.WaitFor("label:Edit image", 2*time.Second)
	app.Press("label:Edit image")
	app.Advance(0)

	app.Find("label:Draw")
	app.Find("label:Blur")
	app.Find("label:Mosaic")
	app.Find("label:Color Red")
	app.Find("label:Medium brush")

	// Switching to Blur hides color swatches and keeps brush size buttons.
	app.Press("label:Blur")
	app.Advance(0)
	if len(app.Query("label:Color Red")) != 0 {
		t.Fatal("expected color swatches hidden when Blur tool is active")
	}
	app.Find("label:Large brush")
	app.Press("label:Large brush")
	app.Advance(0)
	if len(app.Query("label:Color Red")) != 0 {
		t.Fatal("changing brush size while in Blur tool should not switch back to Draw")
	}

	// Switching to Mosaic also keeps brush size buttons and hides color swatches.
	app.Press("label:Mosaic")
	app.Advance(0)
	if len(app.Query("label:Color Red")) != 0 {
		t.Fatal("expected color swatches hidden when Mosaic tool is active")
	}
	app.Find("label:Small brush")

	// On a narrower window, the Draw toolbar wraps to a second row instead of clipping.
	app.Press("label:Draw")
	app.Resize(540, 680)
	app.Advance(0)
	tb := app.Find("id:image-editor-toolbar").WindowFrame()
	drawBtn := app.Find("label:Draw").WindowFrame()
	largeBrush := app.Find("label:Large brush").WindowFrame()
	if largeBrush.Origin.Y <= drawBtn.Origin.Y {
		t.Fatalf("expected toolbar to wrap onto second row at 540pt width: draw=%+v largeBrush=%+v", drawBtn, largeBrush)
	}
	if largeBrush.Origin.X+largeBrush.Size.Width > tb.Origin.X+tb.Size.Width+0.5 {
		t.Fatalf("wrapped brush button clipped outside toolbar: brush=%+v toolbar=%+v", largeBrush, tb)
	}
}

func encodeTestPNG(t *testing.T, img *image.RGBA) ([]byte, error) {
	t.Helper()
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}
