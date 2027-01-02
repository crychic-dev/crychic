// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/mediacodec"
	"crychic/internal/state"
	"crychic/internal/ui/format"
	"crychic/internal/ui/mediaview"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// inlineImageMaxEdge bounds timeline pictures. Attachment tiles and the
// lightbox reuse these pixels while their own size loads.
const inlineImageMaxEdge = mxmedia.InlineImageMaxEdge

func (a *App) mediaSource() mediaview.Source {
	return mediaview.Source{
		State: &a.pictures,
		Media: func() backend.Media {
			_ = a.trackedAccountKey()
			return a.mediaManager()
		},
		RetryGen: a.mediaRetryGen,
	}
}

func (a *App) mediaManager() backend.Media {
	if a.matrix != nil {
		return a.matrix.Media()
	}
	return nil
}

// copyImageFromMessage copies a timeline image or sticker message to the
// system clipboard, fetching the original bytes from cache or homeserver
// without saving to the user's Downloads folder.
func (a *App) copyImageFromMessage(cx *core.Scope, m *state.Message) {
	if m == nil || m.MediaMXC == "" {
		return
	}
	a.copyImageToClipboard(cx, "", m.MediaMXC, m.MediaFile, m.MediaMime, nil, nil)
}

// copyImageToClipboard puts either a local file or a Matrix MXC image onto
// the system clipboard. PNG/JPEG bytes are copied directly; other raster
// formats (e.g. WebP, GIF) are encoded to PNG for universal clipboard support.
func (a *App) copyImageToClipboard(
	cx *core.Scope,
	localPath string,
	mxc id.ContentURIString,
	encFile *event.EncryptedFileInfo,
	mimeHint string,
	onStart func(),
	acceptResult func() bool,
) {
	if localPath == "" && (mxc == "" || a.matrix == nil) {
		return
	}
	if onStart != nil {
		onStart()
	}
	svc := a.matrix
	go func() {
		var (
			raw  []byte
			mime string
			err  error
		)
		if localPath != "" {
			raw, err = os.ReadFile(localPath)
			mime = mimeHint
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if mgr := svc.Media(); mgr != nil {
				raw, mime, err = mgr.FetchOriginalBytes(ctx, mxc, encFile)
			} else {
				err = mxerr.ErrClientUnavailable
			}
			if mime == "" {
				mime = mimeHint
			}
		}

		var (
			imgBytes []byte
			isSVG    bool
		)
		if err == nil {
			imgBytes, isSVG, err = normalizeClipboardImageBytes(raw, mime)
		}

		cx.Post(func() {
			if acceptResult != nil && !acceptResult() {
				return
			}
			if err != nil {
				a.showErrorToast(err, locales.AttachCopyImageFailed(cx, format.MatrixError(locales.For(cx), err)))
				return
			}
			if isSVG {
				cx.WriteClipboardItems([]core.ClipboardItem{{
					Representations: []core.ClipboardRepresentation{
						{Type: "image/svg+xml", Data: imgBytes},
						{Type: "text/plain", Data: imgBytes},
					},
				}})
			} else {
				cx.SetClipboardImage(imgBytes)
			}
			a.showToast(locales.AttachCopiedImage(cx))
		})
	}()
}

func normalizeClipboardImageBytes(raw []byte, mime string) (data []byte, isSVG bool, err error) {
	if len(raw) == 0 {
		return nil, false, os.ErrInvalid
	}
	// PNG and JPEG are supported natively by all desktop clipboards.
	switch mediacodec.SniffMIME(raw[:min(len(raw), mediacodec.SniffBytes)]) {
	case "image/png", "image/jpeg":
		return raw, false, nil
	case mediacodec.SVGMIME:
		return raw, true, nil
	}
	if strings.Contains(strings.ToLower(mime), "svg") {
		return raw, true, nil
	}
	rgba, decErr := mediacodec.Decode(context.Background(), raw, 0)
	if decErr != nil {
		return nil, false, decErr
	}
	data, _, encErr := mediacodec.Encode(rgba, mediacodec.PurposeClipboard)
	if encErr != nil {
		return nil, false, encErr
	}
	return data, false, nil
}
