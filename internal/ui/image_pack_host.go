// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"cmp"
	"context"
	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/ui/format"
	"crychic/internal/ui/imagepacks"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/lightbox"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"
)

const imagePackActionTimeout = 30 * time.Second

func (s *settingsState) showPackPreview() bool {
	return s.activeSection() == "stickers" && s.previewPack.Get() != nil
}

func (a *App) imagePackSubscriptionBusy(pack mxmodel.ImagePackSubscription) bool {
	pending := a.imagePackSubscriptionsPending
	return pending != nil && pending.Get(imagepacks.Key{Service: a.matrix, RoomID: pack.RoomID, StateKey: pack.StateKey})
}

func (a *App) imagePackSource() imagepacks.Source {
	a.observeService()
	if a.matrix == nil {
		return imagepacks.Source{}
	}
	return imagepacks.Source{Service: a.matrix, Revision: a.matrix.ImagePackDiscoveryRevision()}
}

func (a *App) personalImageSource() imagepacks.Source {
	// Personal account data can change without a room pack discovery revision.
	if a.serviceRev == nil {
		return a.imagePackSource()
	}
	return imagepacks.Source{Service: a.matrix, Revision: a.serviceRev.Get()}
}

func (a *App) removePersonalImage(cx *core.Scope, code string, done func(error)) {
	if done == nil || cx == nil || cx.Disposed() {
		return
	}
	svc := a.matrix
	if svc == nil {
		done(mxerr.ErrClientUnavailable)
		return
	}
	a.runMatrixOp(cx, matrixOp{
		Timeout: imagePackActionTimeout,
		Work: func(ctx context.Context, svc backend.Service) error {
			return svc.RemovePersonalImage(ctx, code)
		},
		Finally: func() {
			if a.matrix != svc {
				done(nil)
			}
		},
		OnDone: done,
	})
}

func stagePickedImageFile(file core.File) (string, func(), error) {
	if file.Path != "" {
		var cleanup func()
		if file.Temporary {
			path := file.Path
			cleanup = func() { _ = os.Remove(path) }
		}
		return file.Path, cleanup, nil
	}
	src, err := file.Open()
	if err != nil {
		return "", nil, err
	}
	defer src.Close()
	tmp, err := os.CreateTemp("", "crychic-personal-image-*")
	if err != nil {
		return "", nil, err
	}
	path := tmp.Name()
	_, copyErr := io.Copy(tmp, src)
	closeErr := tmp.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = os.Remove(path)
		return "", nil, err
	}
	return path, func() { _ = os.Remove(path) }, nil
}

func (s *settingsState) pickPersonalImage() {
	if s.app.matrix == nil {
		return
	}
	pickImageFiles(s.cx, locales.PersonalImagePickTitle(s.cx), locales.CommonSelect(s.cx), func(files []core.File, err error) {
		if err != nil {
			s.app.showToast(locales.PersonalImagePickFailed(s.cx, err.Error()))
			return
		}
		if len(files) == 0 {
			return
		}
		f := files[0]
		localPath, cleanup, stageErr := stagePickedImageFile(f)
		if stageErr != nil {
			s.app.showToast(locales.PersonalImagePickFailed(s.cx, stageErr.Error()))
			return
		}
		name := cmp.Or(f.Name, filepath.Base(localPath))
		baseName := strings.TrimSuffix(name, filepath.Ext(name))
		s.app.openSaveCustomEmojiDialog(&saveEmojiTarget{
			LocalPath:          localPath,
			LocalCleanup:       cleanup,
			Filename:           name,
			MIME:               f.MIME,
			SuggestedShortcode: mxmodel.SuggestImagePackShortcode(baseName),
			Body:               baseName,
			IsSticker:          true,
			SelectableUsage:    true,
		})
	})
}

func (a *App) setImagePackSubscription(pack mxmodel.ImagePackSubscription, watched bool, onOK func()) {
	key := imagepacks.Key{Service: a.matrix, RoomID: pack.RoomID, StateKey: pack.StateKey}
	pending := a.imagePackSubscriptionsPending
	if key.Service == nil || pending == nil || pending.GetUntracked(key) {
		return
	}
	root := a.chatRootScope()
	if runMatrixOpResult(a, root, matrixOpResult[bool]{
		Timeout: imagePackActionTimeout,
		Work: func(ctx context.Context, svc backend.Service) (bool, error) {
			if !watched {
				return true, svc.SetRoomPackWatched(ctx, pack.RoomID, pack.StateKey, false)
			}
			if svc.IsImagePackWatched(ctx, pack.RoomID, pack.StateKey) {
				return false, nil
			}
			return true, svc.SubscribeToDiscoveredPack(ctx, pack.RoomID, pack.StateKey)
		},
		Finally:  func() { pending.Set(key, false) },
		ErrToast: func(_ *core.Scope, reason string) string { return reason },
		OnOK: func(changed bool) {
			if !changed {
				return
			}
			if watched {
				a.showToast(locales.DetailsPackLoadedToast(root, pack.Name))
			} else {
				a.setStickerPackHidden(pack.RoomID, pack.StateKey, false)
				a.showToast(locales.DetailsPackUnloadedToast(root, pack.Name))
			}
			if onOK != nil {
				onOK()
			}
		},
	}) {
		pending.Set(key, true)
	}
}

func (a *App) openImagePackPreviewDialog(initial imagepacks.Target) {
	presentPopup(a, "image-pack-preview", initial, func(cx *core.Scope, current func() imagepacks.Target, _ func()) kit.PopupSpec {
		return a.packHost().PreviewPopup(cx, current)
	})
}

// showPackGallery opens the lightbox on the item at index.
func (a *App) showPackGallery(items []state.CustomEmoji, index int) {
	if a.lightbox == nil {
		return
	}
	gallery := make([]*lightbox.Target, 0, len(items))
	selectedIdx := -1
	for i, em := range items {
		if em.URL == "" {
			continue
		}
		caption := em.Body
		if caption == "" {
			caption = ":" + em.Shortcode + ":"
		}
		if i == index {
			selectedIdx = len(gallery)
		}
		gallery = append(gallery, &lightbox.Target{
			MXC:          em.URL,
			Caption:      caption,
			MIME:         em.MIME,
			IsSticker:    true,
			ReadOnly:     true,
			GalleryIndex: len(gallery),
			Thumb:        mxmedia.Ref{MXC: em.URL, Use: mxmedia.Inline, Size: kit.StickerThumbEdge},
		})
	}
	if selectedIdx < 0 {
		return
	}
	for _, g := range gallery {
		g.Gallery = gallery
	}
	a.lightbox.Set(gallery[selectedIdx])
}

func (s *settingsState) packPage() imagepacks.Page {
	return imagepacks.Page{Tab: s.stickersTab, Query: s.stickersQuery, Preview: s.previewPack}
}

func (s *settingsState) packHost() imagepacks.Host {
	host := s.app.packHost()
	host.AddPersonal = s.pickPersonalImage
	return host
}

func (a *App) packHost() imagepacks.Host {
	return imagepacks.Host{
		Media:     a.mediaSource(),
		Discovery: a.imagePackSource,
		Personal:  a.personalImageSource,
		Busy:      a.imagePackSubscriptionBusy,
		Subscribe: a.setImagePackSubscription,
		Hidden: func(roomID id.RoomID, stateKey string) bool {
			return a.accountSnapshot != nil && isStickerPackHidden(a.accountSnapshot.Get().HiddenStickerPacks, roomID, stateKey)
		},
		SetHidden:      a.setStickerPackHidden,
		RemovePersonal: a.removePersonalImage,
		Export:         a.exportRoomImagePack,
		OpenRoomPacks:  func(cx *core.Scope, roomID id.RoomID) { a.openDetailsPage(cx, roomID, detailsPageStickers) },
		ShowGallery:    a.showPackGallery,
		ShowError: func(cx *core.Scope, err error) {
			a.showErrorToast(err, format.MatrixError(locales.For(cx), err))
		},
	}
}
