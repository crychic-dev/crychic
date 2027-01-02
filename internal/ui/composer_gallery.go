// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/ui/format"
)

type galleryMode uint8

const (
	galleryOff galleryMode = iota
	gallerySelected
	gallerySending
)

// accountTarget keys a composer's draft, uploads and gallery choice.
type accountTarget struct {
	accountID string
	composerTarget
}

// accountTargetOf is target in the active account.
func (a *App) accountTargetOf(target composerTarget) accountTarget {
	return accountTarget{accountID: a.trackedAccountKey(), composerTarget: target}
}

func (a *App) galleryMode(target composerTarget) galleryMode {
	return a.galleryModes.Get(a.accountTargetOf(target))
}

func (a *App) setGalleryMode(target composerTarget, mode galleryMode) {
	a.galleryModes.Set(a.accountTargetOf(target), mode)
}

func (a *App) sendComposerGallery(cx *core.Scope, cs *composerState, target composerTarget, sender composerSender, gallery mxmodel.Gallery, onSent func(id.RoomID)) {
	finish, lease := cs.startSend(), cs.lease
	svc := a.matrix
	draft := cs.draft.Get()
	lastInput := a.activity.last.Load()
	key := a.accountTargetOf(target)
	a.galleryModes.Set(key, gallerySending)
	go func() {
		err := sender.SendGallery(context.Background(), target.Room, gallery)
		// The originating room or thread view may already have closed.
		a.postToApp(func(root *core.Scope) {
			defer finish()
			if err != nil {
				if !cs.current(lease) {
					a.galleryModes.Set(key, gallerySelected)
					return
				}
				mode := galleryOff
				if len(a.roomUploadIDs(target)) >= 2 {
					mode = gallerySelected
				}
				a.galleryModes.Set(key, mode)
				a.showErrorToast(err, locales.ChatSendFailed(root, format.MatrixError(locales.For(root), err)))
				return
			}
			a.galleryModes.Set(key, galleryOff)
			a.consumeAccountUploads(key, gallery.Items)
			a.recordComposerSend(target.Room, !gallery.Caption.IsBlank(), len(gallery.Items), gallery.Formatted)
			recordSentDraftEmoji(svc, target.Room, gallery.Caption, gallery.Formatted)
			if a.consumeSentDraft(cs, lease, draft, gallery.Relation.ReplyTo) && !cx.Disposed() && a.activity.last.Load() == lastInput {
				onSent(target.Room)
			}
		})
	}()
}
