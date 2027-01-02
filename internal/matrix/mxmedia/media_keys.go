// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

import (
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/mediacodec"
	"crychic/internal/state"
)

// InlineImageMaxEdge bounds timeline pictures, which uploads prefill.
const InlineImageMaxEdge = 720

// Use is what a picture is shown as. It decides where the picture is
// fetched from and whether it stays in memory.
type Use uint8

const (
	// Inline is a picture in the timeline, a tile or a pack icon,
	// bounded by Size and kept in memory. Animated formats play.
	Inline Use = iota
	// Avatar is a square avatar cropped to Size pixels.
	Avatar
	// Emoji is a custom emoji or sticker: the original upload, which
	// plays when animated whatever its MIME type says.
	Emoji
	// Preview is a large picture shown one at a time, bounded by Size
	// and not kept in memory, so it does not evict the timeline's pictures.
	Preview
	// Original is the upload itself, at most 4096 pixels a side, not
	// kept in memory. An animation also keeps its bytes, to play.
	Original
)

// Ref names a picture and how it is shown.
type Ref struct {
	MXC  id.ContentURIString
	File *event.EncryptedFileInfo
	// MIME is the event's info.mimetype, when known.
	MIME string
	// Animated is the event's info.is_animated, when set.
	Animated *bool
	// Pixels requests a decoded first frame, for example for spoiler colours.
	Pixels bool
	Use    Use
	// Size bounds the picture's longer side in pixels.
	Size int
	// ThumbMXC and ThumbFile name the thumbnail an encrypted picture's
	// event carries, which Inline shows instead of downloading and
	// decrypting the whole upload: the homeserver cannot thumbnail
	// ciphertext.
	ThumbMXC  id.ContentURIString
	ThumbFile *event.EncryptedFileInfo
	ThumbMIME string
}

// MessageMediaRef names the picture an image, sticker or video message
// shows: a video shows its thumbnail, and its MXC is empty when it has none.
func MessageMediaRef(m *state.Message, size int) Ref {
	if m.IsVideo() {
		return Ref{Pixels: m.MediaSpoiler.Marked, MXC: m.MediaThumbMXC, File: m.MediaThumbFile, MIME: m.MediaThumbMime, Use: Inline, Size: size}
	}
	use := Inline
	if m.IsSticker {
		use = Emoji
	}
	return Ref{
		Pixels: m.MediaSpoiler.Marked, MXC: m.MediaMXC, File: m.MediaFile, MIME: m.MediaMime, Animated: m.MediaAnimated, Use: use, Size: size,
		ThumbMXC: m.MediaThumbMXC, ThumbFile: m.MediaThumbFile, ThumbMIME: m.MediaThumbMime,
	}
}

// NeedsUpload reports whether showing ref takes the uploaded file itself,
// since the homeserver's thumbnails drop animation and vector shapes.
func (ref Ref) NeedsUpload() bool {
	switch ref.Use {
	case Avatar:
		return false
	case Emoji, Original:
		return true
	case Preview:
		return mediacodec.IsVectorMIME(ref.MIME)
	}
	animated := mediacodec.IsAnimatableMIME(ref.MIME)
	if ref.Animated != nil {
		// is_animated beats the MIME guess: a static GIF or WebP gets a
		// thumbnail, an APNG sent as image/png still plays. The decoder
		// re-checks the bytes, so a wrong true only costs the full download.
		animated = *ref.Animated
	}
	return animated || mediacodec.IsVectorMIME(ref.MIME)
}

// ShowsThumbnail reports whether ref is shown from the thumbnail its
// encrypted event carries.
func (ref Ref) ShowsThumbnail() bool {
	return ref.Use == Inline && ref.File != nil && ref.ThumbMXC != "" && !ref.NeedsUpload()
}

// DecodedMIME returns the media type of the picture ref is decoded from,
// or "" when the homeserver makes it as a thumbnail, whose type only its
// response tells.
func (ref Ref) DecodedMIME() string {
	mxc, file := ref.MXC, ref.File
	if ref.ShowsThumbnail() {
		mxc, file = ref.ThumbMXC, ref.ThumbFile
	}
	switch {
	case ref.Use == Avatar, !ref.NeedsUpload() && file == nil:
		return ""
	case ref.ThumbMXC != "" && mxc == ref.ThumbMXC:
		return ref.ThumbMIME
	}
	return ref.MIME
}
