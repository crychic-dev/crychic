// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"errors"
	"fmt"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
)

func avatarCacheKey(mxc id.ContentURIString, size int) string {
	if size <= 0 {
		size = 96
	}
	return fmt.Sprintf("avatar:%d:%s", size, mxc)
}

func imageMemKey(mxc id.ContentURIString, maxEdge int) string {
	if maxEdge <= 0 {
		maxEdge = 720
	}
	return fmt.Sprintf("img:%d:%s", maxEdge, mxc)
}

func imageDiskKey(mxc id.ContentURIString, encrypted bool, maxEdge int) string {
	if encrypted {
		return "img:enc:" + string(mxc)
	}
	if maxEdge <= 0 {
		maxEdge = 720
	}
	return fmt.Sprintf("img:%d:%s", maxEdge, mxc)
}

func mediaMemKey(mxc id.ContentURIString, maxEdge int) string {
	if maxEdge <= 0 {
		maxEdge = 720
	}
	return fmt.Sprintf("media:%d:%s", maxEdge, mxc)
}

func mediaOrigDiskKey(mxc id.ContentURIString, encrypted bool) string {
	if encrypted {
		return "img:enc:" + string(mxc)
	}
	return "img:orig:" + string(mxc)
}

var (
	errNoMedia      = errors.New("missing media URI")
	ErrNoMediaCache = errors.New("media cache unavailable")
)

// mediaSource is the homeserver endpoint a fetch downloads from.
type mediaSource uint8

const (
	// sourceThumbnailCrop and sourceThumbnailScale ask /thumbnail for a
	// server-side thumbnail and fall back to /download when the server cannot
	// thumbnail the file.
	sourceThumbnailCrop mediaSource = iota
	sourceThumbnailScale
	// sourceOriginal downloads the uploaded file itself.
	sourceOriginal
)

// mediaRequest is one fetch through the shared pipeline: L1 memory, then the
// disk cache, then the homeserver.
type mediaRequest struct {
	mxc     id.ContentURIString
	encFile *event.EncryptedFileInfo
	// memKey names the result in L1, the in-flight table and the negative cache.
	memKey  string
	diskKey string
	source  mediaSource
	// maxEdge bounds the decoded bitmap and the thumbnail asked for; 0 keeps
	// the full size.
	maxEdge int
	// maxAnimated keeps an animated image of at most this many bytes as
	// bytes for native playback; 0 shows every animation still.
	maxAnimated int64
	// pixels decodes still pictures to RGBA before delivering them to the UI.
	pixels bool
	// keep stores the result in L1.
	keep bool
	// small sends the download through the short-timeout avatar client.
	small    bool
	maxBytes int64
	// maxDiskBytes skips the disk cache for larger files; 0 stores any size.
	maxDiskBytes int64
	timeout      time.Duration
}

func avatarRequest(mxc id.ContentURIString, size int) mediaRequest {
	if size <= 0 {
		size = 96
	}
	key := avatarCacheKey(mxc, size)
	return mediaRequest{
		mxc: mxc, memKey: key, diskKey: key, source: sourceThumbnailCrop, maxEdge: size,
		// A recycled row needs pixels immediately even if the platform's
		// decoded image cache evicted this thumbnail.
		pixels: true, keep: true, small: true, maxBytes: maxAvatarDownloadBytes, timeout: 20 * time.Second,
	}
}

func imageRequest(mxc id.ContentURIString, encFile *event.EncryptedFileInfo, maxEdge int, keep bool) mediaRequest {
	if maxEdge <= 0 {
		maxEdge = 720
	}
	source := sourceThumbnailScale
	if encFile != nil {
		// The homeserver cannot thumbnail ciphertext.
		source = sourceOriginal
	}
	return mediaRequest{
		mxc: mxc, encFile: encFile, memKey: imageMemKey(mxc, maxEdge), diskKey: imageDiskKey(mxc, encFile != nil, maxEdge),
		source: source, maxEdge: maxEdge, keep: keep, maxBytes: mxmedia.MaxImageDownloadBytes, timeout: 30 * time.Second,
	}
}

// uploadRequest fetches the uploaded file itself, since thumbnails drop
// animation and vector shapes.
func uploadRequest(mxc id.ContentURIString, encFile *event.EncryptedFileInfo, maxEdge int) mediaRequest {
	if maxEdge <= 0 {
		maxEdge = 720
	}
	return mediaRequest{
		mxc: mxc, encFile: encFile, memKey: mediaMemKey(mxc, maxEdge), diskKey: mediaOrigDiskKey(mxc, encFile != nil),
		source: sourceOriginal, maxEdge: maxEdge, maxAnimated: maxAnimatedImageBytes, keep: true, maxBytes: mxmedia.MaxImageDownloadBytes, timeout: 30 * time.Second,
	}
}

// maxOriginalEdge bounds an original picture's bitmap, as Telegram's
// viewer bounds what it shows (kMaxDisplayImageSize): one 4096 pixels a side
// takes 64 MB, a 48 MP photo at full size 192 MB.
const maxOriginalEdge = 4096

func originalRequest(mxc id.ContentURIString, encFile *event.EncryptedFileInfo) mediaRequest {
	return mediaRequest{
		mxc: mxc, encFile: encFile, memKey: "img:orig:" + string(mxc), diskKey: mediaOrigDiskKey(mxc, encFile != nil),
		source: sourceOriginal, maxEdge: maxOriginalEdge, maxAnimated: mxmedia.MaxViewerAnimatedBytes, maxBytes: maxAttachmentDownloadBytes, maxDiskBytes: maxAttachmentCacheBytes, timeout: 45 * time.Second,
	}
}

// peek returns the L1 entry under key without I/O and promotes it.
func (m *Manager) peek(key string) *mxmedia.Image {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.memGetLocked(key)
}

func withPixels(ref mxmedia.Ref, req mediaRequest) mediaRequest {
	if ref.Pixels && !req.pixels {
		req.pixels = true
		req.memKey += "/rgba"
	}
	return req
}

func requestFor(ref mxmedia.Ref) mediaRequest {
	return withPixels(ref, sourceRequest(ref))
}

func sourceRequest(ref mxmedia.Ref) mediaRequest {
	switch {
	case ref.Use == mxmedia.Avatar:
		return avatarRequest(ref.MXC, ref.Size)
	case ref.Use == mxmedia.Preview && ref.NeedsUpload():
		return originalRequest(ref.MXC, ref.File)
	case ref.Use == mxmedia.Preview:
		req := imageRequest(ref.MXC, ref.File, ref.Size, false)
		req.pixels = true
		return req
	case ref.Use == mxmedia.Original:
		req := originalRequest(ref.MXC, ref.File)
		req.pixels = true
		return req
	case ref.NeedsUpload():
		return uploadRequest(ref.MXC, ref.File, ref.Size)
	case ref.ShowsThumbnail():
		return imageRequest(ref.ThumbMXC, ref.ThumbFile, ref.Size, true)
	}
	return imageRequest(ref.MXC, ref.File, ref.Size, true)
}

// fallbackRequest returns the full encrypted image request when an inline
// encrypted image tried its thumbnail first and the thumbnail failed.
func fallbackRequest(ref mxmedia.Ref) (mediaRequest, bool) {
	if ref.Use == mxmedia.Inline && ref.File != nil && ref.ThumbMXC != "" && ref.MXC != "" && ref.MXC != ref.ThumbMXC {
		return withPixels(ref, imageRequest(ref.MXC, ref.File, ref.Size, true)), true
	}
	return mediaRequest{}, false
}
