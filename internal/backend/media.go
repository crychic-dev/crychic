// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
)

// Media fetches and caches pictures and files.
type Media interface {
	CachedMediaFile(ctx context.Context, ref mxmedia.FileRef) (string, bool)
	ClearFailure(ref mxmedia.Ref)
	DiscardPartialDownload(mxc id.ContentURIString, encFile *event.EncryptedFileInfo)
	DownloadAttachment(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo, filename string, destDir string, expectedSize int64, onProgress func(downloaded int64, total int64)) (string, error)
	ExternalRetryAfter(rawURL string) time.Duration
	Fetch(ctx context.Context, ref mxmedia.Ref) (*mxmedia.Image, error)
	FetchBoundedBytes(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo, maxBytes int64) ([]byte, error)
	FetchExternal(ctx context.Context, rawURL string) (*mxmedia.Image, error)
	FetchOriginalBytes(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo) ([]byte, string, error)
	FetchWithProgress(ctx context.Context, ref mxmedia.Ref, onProgress func(done int64, total int64)) (*mxmedia.Image, error)
	InvalidateMediaFile(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo)
	InvalidateOriginal(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo)
	MediaFile(ctx context.Context, ref mxmedia.FileRef, onProgress func(downloaded int64, total int64)) (string, error)
	OpenStream(ctx context.Context, ref mxmedia.FileRef) (mxmedia.Stream, bool)
	Peek(ref mxmedia.Ref) *mxmedia.Image
	PeekExternal(rawURL string) *mxmedia.Image
	RetryAfter(ref mxmedia.Ref) (time.Duration, bool)
	RetryGeneration() uint64
	SaveAttachmentAs(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo, path string, expectedSize int64, onProgress func(downloaded int64, total int64)) (string, error)
}
