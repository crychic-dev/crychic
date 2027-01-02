// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

import (
	"image"
	"image/color"
	"testing"
)

func TestImageEditorRotateCropDraw(t *testing.T) {
	t.Parallel()
	// 4x2 image with distinct corner pixels.
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	red := color.RGBA{R: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	src.SetRGBA(0, 0, red)
	src.SetRGBA(3, 0, green)
	src.SetRGBA(0, 1, blue)

	// Rotate 90° CW: 4x2 -> 2x4; (0,0) -> (1,0), (3,0) -> (1,3), (0,1) -> (0,0).
	cw := rotateRGBA90CW(src)
	if cw.Bounds().Dx() != 2 || cw.Bounds().Dy() != 4 {
		t.Fatalf("rotateRGBA90CW bounds = %v, want 2x4", cw.Bounds())
	}
	if cw.RGBAAt(1, 0) != red || cw.RGBAAt(1, 3) != green || cw.RGBAAt(0, 0) != blue {
		t.Fatalf("rotateRGBA90CW pixel mismatch: (1,0)=%v (1,3)=%v (0,0)=%v", cw.RGBAAt(1, 0), cw.RGBAAt(1, 3), cw.RGBAAt(0, 0))
	}

	// Rotate 90° CCW back to 4x2: restores original pixels.
	back := rotateRGBA90CCW(cw)
	if back.Bounds().Dx() != 4 || back.Bounds().Dy() != 2 {
		t.Fatalf("rotateRGBA90CCW bounds = %v, want 4x2", back.Bounds())
	}
	if back.RGBAAt(0, 0) != red || back.RGBAAt(3, 0) != green || back.RGBAAt(0, 1) != blue {
		t.Fatalf("rotateRGBA90CCW did not restore original pixels")
	}

	// Crop 10x10 -> 4x5.
	big := image.NewRGBA(image.Rect(0, 0, 10, 10))
	big.SetRGBA(3, 4, red)
	cropped := cropRGBA(big, image.Rect(2, 3, 6, 8))
	if cropped.Bounds().Dx() != 4 || cropped.Bounds().Dy() != 5 {
		t.Fatalf("cropRGBA bounds = %v, want 4x5", cropped.Bounds())
	}
	if cropped.RGBAAt(1, 1) != red {
		t.Fatalf("cropped pixel (1,1) = %v, want red", cropped.RGBAAt(1, 1))
	}

	// Draw brush segment across 20x20 image.
	canvas := image.NewRGBA(image.Rect(0, 0, 20, 20))
	drawBrushSegment(canvas, 2, 10, 18, 10, green, 2)
	if canvas.RGBAAt(10, 10) != green {
		t.Fatalf("expected center of brush stroke to be green, got %v", canvas.RGBAAt(10, 10))
	}

	// Verify unzoomStagePoint inverts a 2x center-anchored zoom + pan.
	ux, uy := unzoomStagePoint(620, 350, 800, 500, 2.0, 20, -10)
	if ux != 500 || uy != 305 {
		t.Fatalf("unzoomStagePoint = (%.1f, %.1f), want (500.0, 305.0)", ux, uy)
	}
}
