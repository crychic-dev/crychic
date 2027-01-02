// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/ui/lightbox"
)

func TestLightboxEditedTargetDetails(t *testing.T) {
	t.Parallel()
	original := &lightbox.Target{
		MXC: "mxc://example.org/photo", EventID: "$original", Filename: "photo.jpg", MIME: "image/jpeg",
		Width: 40, Height: 20, Size: 12345,
	}
	e := lightbox.NewEditor(image.NewRGBA(image.Rect(0, 0, 40, 20)))
	e.Rotate(true)
	e.Crop = image.Rect(2, 3, 16, 34)
	e.ApplyCrop()
	next, err := e.Export(original)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(next.Data))
	if err != nil {
		t.Fatal(err)
	}
	if next.Width != 14 || next.Height != 31 || next.Size != int64(len(next.Data)) || next.MXC != "" || next.EventID != "" {
		t.Fatalf("edited target: %dx%d, %d bytes, MXC %q, event %q", next.Width, next.Height, next.Size, next.MXC, next.EventID)
	}
	want := mediaDetails{Name: "photo.png", Width: cfg.Width, Height: cfg.Height, Size: next.Size, Format: "PNG"}
	if got := lightboxMediaDetails(next); got != want {
		t.Fatalf("details = %+v, want %+v", got, want)
	}
	upload := e.EditedTarget(&lightbox.Target{UploadID: 7, Filename: "photo.jpg"}, next.MIME, next.Size)
	upload.LocalPath = "photo.png"
	if got := lightboxMediaDetails(upload); upload.UploadID != 7 || got != want {
		t.Fatalf("upload %d details = %+v, want %+v", upload.UploadID, got, want)
	}
}

func TestLightboxPreviewCannotStartEdit(t *testing.T) {
	t.Parallel()
	for _, target := range []*lightbox.Target{{MXC: "mxc://example.org/photo"}, {LocalPath: "pending.png", UploadID: 7}} {
		m := resolveLightboxMedia(target)
		m.preview = image.NewRGBA(image.Rect(0, 0, 8, 8))
		if shown, _ := m.pixels(); shown != m.preview || m.editable() {
			t.Fatal("thumbnail must be visible but never editable")
		}
		m.original = image.NewRGBA(image.Rect(0, 0, 80, 80))
		m.loading = true
		if m.editable() {
			t.Fatal("accepted a retained frame while refreshing")
		}
		m.loading = false
		if shown, _ := m.pixels(); shown != m.original || !m.editable() {
			t.Fatal("loaded original must replace the thumbnail and allow editing")
		}
	}
}

func TestLightboxCropSubmodeHeaderAndBack(t *testing.T) {
	t.Parallel()
	a, app := startLayerEditor(t)

	// Main edit mode shows Cancel + Done and the Crop tool button.
	app.Find("text:Done")
	app.Press("label:Crop")
	app.Advance(0)

	// Crop sub-mode replaces Done with Apply Crop (disabled while crop covers
	// the full image) and hides the other tool buttons.
	if app.Exists("text:Done") {
		t.Fatal("outer Done remained visible during Crop sub-mode")
	}
	if app.Exists("label:Draw") {
		t.Fatal("other tool buttons remained visible during Crop sub-mode")
	}
	// Apply Crop is disabled while crop matches the full image.
	if !app.Find("text:Apply Crop").Parent.Parent.Props.Disabled {
		t.Fatal("Apply Crop should be disabled while crop matches full image")
	}

	// Cancel exits Crop sub-mode and returns to the main editor (not closing edit mode).
	app.Press("text:Cancel")
	app.Advance(0)
	app.Find("text:Done")
	app.Find("label:Crop")

	// Enter Crop again, drag a sub-rectangle, then verify dragging a second
	// crop area never shifts the picture frame or toolbar height.
	app.Press("label:Crop")
	app.Advance(0)
	toolbarBefore := app.Find("id:image-editor-toolbar").WindowFrame()
	picBefore := app.Find("id:lightbox-picture").WindowFrame()
	pic := app.Find("id:lightbox-picture").Frame
	app.Pan("id:image-editor-viewport",
		core.Point{},
		core.Point{X: pic.Size.Width * 0.5, Y: pic.Size.Height * 0.5},
	)
	app.Advance(0)
	if got := app.Find("id:image-editor-toolbar").WindowFrame(); got != toolbarBefore {
		t.Fatalf("crop drag shifted toolbar frame: %+v -> %+v", toolbarBefore, got)
	}
	if got := app.Find("id:lightbox-picture").WindowFrame(); got != picBefore {
		t.Fatalf("crop drag shifted picture frame: %+v -> %+v", picBefore, got)
	}
	app.Find("id:image-editor-transform-box")
	app.Press("text:Apply Crop")
	app.Advance(0)
	app.Find("text:Done")
	app.Press("text:Done")
	app.Advance(0)

	cfg, err := png.DecodeConfig(bytes.NewReader(a.lightbox.Get().Data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width >= 400 || cfg.Height >= 300 || cfg.Width < 180 || cfg.Height < 130 {
		t.Fatalf("cropped export size = %dx%d, want ~200x150", cfg.Width, cfg.Height)
	}
}
