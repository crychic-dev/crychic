// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

import (
	"context"
	"fmt"
	"maps"
	"os"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/mediacodec"
	"crychic/internal/msc"
)

// UploadedMedia holds the Matrix event content produced by uploading a local file.
type UploadedMedia struct {
	Content *event.MessageEventContent
	// Extra is merged into Content when sending, for fields FileInfo
	// cannot carry: it omits is_animated when false.
	Extra map[string]any
	MXC   id.ContentURIString
}

// WithSpoiler leaves the snapshot of a send already in progress untouched.
func (u *UploadedMedia) WithSpoiler(marked bool) *UploadedMedia {
	out := *u
	out.Extra = maps.Clone(u.Extra)
	for _, key := range msc.MediaSpoiler.Writes() {
		if marked {
			if out.Extra == nil {
				out.Extra = make(map[string]any)
			}
			out.Extra[key] = true
		} else {
			delete(out.Extra, key)
		}
	}
	return &out
}

// UploadPhase is the step of an upload currently running.
type UploadPhase uint8

const (
	// UploadUploading streams the file bytes to the homeserver.
	UploadUploading UploadPhase = iota
	// UploadPreparing inspects the file before sending bytes.
	UploadPreparing
	// UploadThumbnailing extracts or encodes a preview thumbnail.
	UploadThumbnailing
	// UploadFinishing uploads the thumbnail and caches the sent copy.
	UploadFinishing
)

// UploadProgress reports an upload's current step, transferred bytes, and any
// preview decoded along the way.
type UploadProgress struct {
	Phase     UploadPhase
	Sent      int64
	Total     int64
	Thumbnail *Image
}

// DecodeMediaBytes decodes raw image bytes for previews: an SVG stays a
// document, anything else decodes to a still bitmap within maxEdge (0 keeps
// the full size).
func DecodeMediaBytes(raw []byte, maxEdge int) (*Image, error) {
	return Decode(context.Background(), raw, maxEdge, 0, true)
}

// DecodeViewerBytes decodes raw for the image viewer: as DecodeMediaBytes
// at full size, but an animation also keeps its bytes, to play.
func DecodeViewerBytes(raw []byte) (*Image, error) {
	return Decode(context.Background(), raw, 0, MaxViewerAnimatedBytes, true)
}

// DecodeLocalMedia decodes a local picture for previews: an SVG stays a
// document, anything else decodes to a still bitmap within maxEdge (0 keeps
// the full size).
func DecodeLocalMedia(path string, maxEdge int) (*Image, error) {
	return decodeLocalMedia(path, maxEdge, 0)
}

// DecodeLocalViewer decodes a local picture for the image viewer: as
// DecodeLocalMedia at full size, but an animation also keeps its bytes, to
// play.
func DecodeLocalViewer(path string) (*Image, error) {
	return decodeLocalMedia(path, 0, MaxViewerAnimatedBytes)
}

// decodeLocalMedia decodes the picture at path as Decode does. Only an
// SVG or a picture that may be animated is read whole; any other streams
// into its decoder.
func decodeLocalMedia(path string, maxEdge int, maxAnimated int64) (*Image, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() <= 0 || st.Size() > MaxImageDownloadBytes {
		return nil, fmt.Errorf("picture size %d out of range", st.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var hdr [mediacodec.SniffBytes]byte
	n, _ := f.Read(hdr[:])
	_ = f.Close()
	head := hdr[:n]
	if n > 0 && (mediacodec.IsSVG(head) || st.Size() <= maxAnimated && mayBeAnimated(head)) {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return Decode(context.Background(), raw, maxEdge, maxAnimated, true)
	}
	rgba, err := mediacodec.DecodeFile(context.Background(), path, maxEdge)
	if err != nil {
		return nil, err
	}
	return &Image{RGBA: rgba}, nil
}

// mayBeAnimated reports whether a file starting with head may hold an
// animation: a GIF's second frame can lie past head, so every GIF may.
func mayBeAnimated(head []byte) bool {
	return mediacodec.IsAnimatableMIME(mediacodec.SniffMIME(head)) || mediacodec.IsAnimated(head)
}

// UploadTooLargeError reports a file over the upload size limit, detected
// before any bytes are sent.
type UploadTooLargeError struct {
	Size  int64
	Limit int64
}

func (e *UploadTooLargeError) Error() string {
	return fmt.Sprintf("file is %d bytes, over the %d byte upload limit", e.Size, e.Limit)
}
