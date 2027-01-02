// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

import (
	"errors"
	"image"

	"crychic/internal/mediacodec"
)

const (
	MaxImageDownloadBytes  = 16 * 1024 * 1024 // 16 MiB safety cap per inline image download
	MaxViewerAnimatedBytes = 16 * 1024 * 1024 // 16 MiB cap for the one animation the image viewer plays
)

// Image is media ready to show: the bytes of an animated GIF, WebP or
// APNG for native playback, the source of an SVG document for the UI to
// draw as vectors, the bytes of a still picture, which the UI decodes at
// the size it shows it, or, for a use that needs them, its RGBA pixels.
// An animation decoded for a use that needs pixels holds both its bytes,
// to play, and its first frame.
type Image struct {
	Animated []byte
	SVG      []byte
	Still    []byte
	RGBA     *image.RGBA
}

var (
	ErrMediaTooLarge = errors.New("file is larger than the media cache allows")
	ErrImageTooLarge = mediacodec.ErrImageTooLarge
	ErrMediaBackoff  = errors.New("media fetch in backoff")
)
