// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"image"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/lightbox"
	"crychic/internal/ui/mediaview"
)

func (a *App) pickImageSticker(editor *core.Signal[lightbox.Editor], room id.RoomID) {
	initial := editor.GetUntracked()
	presentPopup(a, "image-editor-sticker", room, func(cx *core.Scope, roomID func() id.RoomID, dismiss func()) kit.PopupSpec {
		op := kit.NewScopedOp(cx)
		busy := core.NewSignal(cx, false)
		errText := core.NewSignal(cx, "")
		pick := func(_ state.CustomEmojiPack, sticker state.CustomEmoji) {
			mgr, ink := a.mediaManager(), a.roles().Text
			busy.Set(true)
			errText.Set("")
			kit.StartScopedOp(op, 30*time.Second, func(ctx context.Context) (*image.RGBA, error) {
				if mgr == nil {
					return nil, mxerr.ErrClientUnavailable
				}
				raw, err := mgr.FetchBoundedBytes(ctx, sticker.URL, nil, mxmedia.MaxImageDownloadBytes)
				if err != nil {
					return nil, err
				}
				return decodeEditorSticker(raw, ink)
			}, func(pixels *image.RGBA, err error) {
				busy.Set(false)
				if err != nil {
					errText.Set(locales.ModalImageFailed(cx))
					return
				}
				current := editor.GetUntracked()
				if current.Original == initial.Original && current.Version == initial.Version && mgr == a.mediaManager() {
					size := current.Pixels.Rect.Size()
					scale := float64(min(size.X, size.Y)) / 3 / float64(max(pixels.Rect.Dx(), pixels.Rect.Dy()))
					current.PutLayer(-1, lightbox.Layer{Pixels: pixels, Scale: scale})
					editor.Set(current)
				}
				dismiss()
			})
		}
		picker := a.newEmojiPickerState(cx, emojiPickerOptions{RoomID: roomID, AllowStickers: true, OnSelectSticker: pick})
		return kit.PopupSpec{
			TitleFunc: func() string { return locales.PickerTabSticker(cx) },
			Width:     kit.Pt(cx, kit.EmojiPickerWidth), Height: kit.Pt(cx, kit.EmojiPickerHeight),
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					op.Cancel()
					dismiss()
				}
			},
			Body: []core.Node{
				picker.stickerTab(cx),
				core.Show{When: busy.Get, Then: kit.RowSpinner},
				kit.InlineError(cx, errText),
			},
		}
	})
}

// Decode the upload, not the picker thumbnail. Animations contribute only
// their first frame and vectors keep their aspect ratio and currentColor.
func decodeEditorSticker(raw []byte, ink core.Color) (*image.RGBA, error) {
	const maxEdge = 1024
	mi, err := mxmedia.DecodeMediaBytes(raw, maxEdge)
	if err != nil {
		return nil, err
	}
	if mi.RGBA != nil {
		return mi.RGBA, nil
	}
	doc := mediaview.ParseVector(mi.SVG)
	if doc == nil {
		return nil, errors.New("invalid sticker image")
	}
	w, h := mediaview.VectorRasterSize(doc, mediaview.VectorRasterKey{Target: maxEdge})
	return core.RasterizeSVG(doc, w, h, ink)
}

func (a *App) presentEditorText(initial lightbox.Layer, build func(cx *core.Scope, value func() lightbox.Layer, dismiss func()) kit.PopupSpec) {
	presentPopup(a, "image-editor-text", initial, build)
}
