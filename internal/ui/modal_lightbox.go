// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"crychic/internal/matrix/media"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/base/textview/highlight"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/mediacodec"
	"crychic/internal/state"
)

// lightboxPixels are a decoded lightbox picture with the image they show,
// keyed by its MXC URI or local path: pixels, or an SVG document.
type lightboxPixels struct {
	key    string
	img    *image.RGBA
	vector *core.SVG
}

type lightboxNeighbors struct {
	prev, next *lightboxTarget
}

// lightboxPicture turns mi into what the lightbox shows, parsing an SVG.
// It blocks, so callers run it off the UI thread.
func (a *App) lightboxPicture(key string, mi *media.Image) lightboxPixels {
	if mi.SVG != nil {
		return lightboxPixels{key: key, vector: a.vectors.parse(mi)}
	}
	return lightboxPixels{key: key, img: mi.RGBA}
}

func (a *App) imageLightboxDialog(cx *core.Scope) core.Node {
	isVideo := func() bool {
		t := a.lightbox.Get()
		return t != nil && t.IsVideo
	}
	viewer := newLightboxViewer(cx, a)
	editor := newLightboxEditor(cx, a, lightboxEditorConfig{
		stageSize:   func() core.Size { return viewer.stageSize.Get() },
		stageBounds: func() (core.Bounds, bool) { return viewer.stageRef.Bounds() },
		transform: func() (scale float32, panX, panY core.Points) {
			return viewer.scale.Get(), viewer.panX.Get(), viewer.panY.Get()
		},
	})
	fullscreen := core.NewSignal(cx, false)
	var (
		enteredOSFullScreen bool
		sawOSFullScreen     bool
		stopRetarget        func() bool
	)
	lightboxFullscreenSpring := core.LayoutTransition{
		Curve:        core.LayoutSpring,
		Response:     260 * time.Millisecond,
		DampingRatio: 1,
	}
	lightboxFullscreenCreate := core.LayoutTransition{
		Curve:    core.LayoutEaseOut,
		Property: core.LayoutOpacity,
		Duration: 160 * time.Millisecond,
	}
	lightboxFullscreenDelete := core.LayoutTransition{
		Curve:    core.LayoutEaseOut,
		Property: core.LayoutOpacity,
		Duration: 140 * time.Millisecond,
	}
	captionHighlighter := highlight.New(cx)
	var (
		captionCachedReady, captionCachedFormatted bool
		captionCachedSrc                           string
		captionCachedBG, captionCachedText         core.Color
		captionCachedDoc                           textview.Document
	)

	localRes := core.NewResource(
		cx,
		func() (string, bool) {
			t := a.lightbox.Get()
			if t == nil || t.LocalPath == "" {
				return "", false
			}
			return t.LocalPath, true
		},
		func(_ context.Context, path string, _ core.ResourceInfo) (lightboxPixels, error) {
			mi, err := media.DecodeLocalMedia(path, 0)
			if err != nil {
				return lightboxPixels{}, err
			}
			return a.lightboxPicture(path, mi), nil
		},
	)

	dataRes := core.NewResource(
		cx,
		func() (*lightboxTarget, bool) {
			t := a.lightbox.Get()
			if t == nil || len(t.Data) == 0 {
				return nil, false
			}
			return t, true
		},
		func(_ context.Context, target *lightboxTarget, _ core.ResourceInfo) (lightboxPixels, error) {
			mi, err := media.DecodeMediaBytes(target.Data, 0)
			if err != nil {
				return lightboxPixels{}, err
			}
			return a.lightboxPicture(target.DataKey, mi), nil
		},
	)

	lightboxRef := func(use media.Use, size int) (media.Ref, bool) {
		t := a.lightbox.Get()
		if t == nil || t.IsVideo || t.LocalPath != "" || len(t.Data) > 0 || t.MXC == "" || a.matrix == nil {
			return media.Ref{}, false
		}
		return media.Ref{MXC: t.MXC, File: t.EncFile, MIME: t.MIME, Use: use, Size: size}, true
	}
	origProgress := core.NewSignal(cx, mediaProgress{})
	origRes := core.NewResource(cx, func() (media.Ref, bool) {
		return lightboxRef(media.Original, 0)
	}, func(ctx context.Context, ref media.Ref, info core.ResourceInfo) (lightboxPixels, error) {
		if info.Refetching {
			a.matrix.Media().InvalidateOriginal(ctx, ref.MXC, ref.File)
		}
		var expectedSize int64
		if t := a.lightbox.GetUntracked(); t != nil && t.MXC == ref.MXC {
			expectedSize = t.Size
		}
		cx.Post(func() { origProgress.Set(mediaProgress{total: expectedSize}) })
		mi, err := a.matrix.Media().FetchWithProgress(ctx, ref, func(done, total int64) {
			if total <= 0 && expectedSize > 0 {
				total = expectedSize
			}
			cx.Post(func() { origProgress.Set(mediaProgress{done, total}) })
		})
		if err != nil || mi == nil {
			return lightboxPixels{}, err
		}
		return a.lightboxPicture(string(ref.MXC), mi), nil
	})
	// A resource keeps its last value after its source goes away, and these
	// pixels are kept nowhere else: drop them once the lightbox closes.
	cx.Effect(func() {
		if a.lightbox.Get() == nil {
			dataRes.Mutate(lightboxPixels{})
			origRes.Mutate(lightboxPixels{})
			origProgress.Set(mediaProgress{})
			viewer.clearDecodedPixels()
		}
	})

	basePixels := func() (*image.RGBA, uint64) {
		t := a.lightbox.Get()
		if t == nil || t.IsVideo {
			return nil, 0
		}
		if t.LocalPath != "" {
			if p, ok := localRes.Get(); ok && p.key == t.LocalPath && p.img != nil {
				return p.img, 3
			}
			if t.UploadID > 0 {
				if u, ok := a.uploads.Get(t.UploadID); ok && u.Thumb != nil && u.Thumb.RGBA != nil {
					return u.Thumb.RGBA, 1
				}
			}
			return nil, 0
		}
		if len(t.Data) > 0 {
			if p, ok := dataRes.Get(); ok && p.key == t.DataKey && p.img != nil {
				return p.img, 4
			}
			if p := viewer.decodedPixels(t); p.img != nil {
				return p.img, 4
			}
			return nil, 0
		}
		if t.MXC == "" || a.matrix == nil {
			return nil, 0
		}
		if p, ok := origRes.Get(); ok && p.key == string(t.MXC) && p.img != nil {
			return p.img, 2
		}
		// Fallback to already-decoded inline preview while the original loads.
		if mi := a.matrix.Media().Peek(t.Thumb); mi != nil && mi.RGBA != nil {
			return mi.RGBA, 1
		}
		return nil, 0
	}

	// currentVector is the SVG document the lightbox shows, drawn as
	// vectors so it stays sharp at every zoom; nil for other pictures.
	currentVector := func() *core.SVG {
		t := a.lightbox.Get()
		if t == nil {
			return nil
		}
		if t.LocalPath != "" {
			if p, ok := localRes.Get(); ok && p.key == t.LocalPath {
				return p.vector
			}
			return nil
		}
		if len(t.Data) > 0 {
			if p, ok := dataRes.Get(); ok && p.key == t.DataKey {
				return p.vector
			}
			return viewer.decodedPixels(t).vector
		}
		if p, ok := origRes.Get(); ok && p.key == string(t.MXC) && p.vector != nil {
			return p.vector
		}
		if a.matrix == nil {
			return nil
		}
		if mi := a.matrix.Media().Peek(t.Thumb); mi != nil && mi.SVG != nil {
			doc, _ := a.vectors.peek(mi)
			return doc
		}
		return nil
	}

	imageLoad := func() (loading bool, err error) {
		t := a.lightbox.Get()
		switch {
		case t == nil || t.IsVideo:
			return false, nil
		case t.LocalPath != "":
			return localRes.Loading(), localRes.Err()
		case len(t.Data) > 0:
			return dataRes.Loading(), dataRes.Err()
		case t.MXC != "":
			return origRes.Loading(), origRes.Err()
		default:
			return false, nil
		}
	}
	// pictureErr is why the picture cannot show, once its loads end.
	pictureErr := func() error {
		loading, err := imageLoad()
		if loading {
			return nil
		}
		return err
	}

	videoCtrl := &videoStageControl{
		loading:         core.NewSignal(cx, false),
		controlsVisible: core.NewSignal(cx, true),
		chromeHovered:   core.NewSignal(cx, false),
	}

	isMediaLoading := func() bool {
		t := a.lightbox.Get()
		if t == nil {
			return false
		}
		if t.IsVideo {
			return videoCtrl.loading.Get()
		}
		loading, _ := imageLoad()
		return loading
	}

	refreshMedia := func() {
		t := a.lightbox.Get()
		if t == nil {
			return
		}
		if t.IsVideo {
			if videoCtrl.refresh != nil {
				videoCtrl.refresh()
			}
			return
		}
		switch {
		case t.LocalPath != "":
			if localRes.Loading() {
				return
			}
			cx.Batch(func() {
				localRes.Mutate(lightboxPixels{})
				localRes.Refetch()
			})
		case len(t.Data) > 0:
			if dataRes.Loading() {
				return
			}
			cx.Batch(func() {
				dataRes.Mutate(lightboxPixels{})
				dataRes.Refetch()
			})
		case t.MXC != "":
			if origRes.Loading() {
				return
			}
			cx.Batch(func() {
				origProgress.Set(mediaProgress{total: t.Size})
				origRes.Mutate(lightboxPixels{})
				origRes.Refetch()
			})
		}
	}

	currentPixels := func() (*image.RGBA, uint64) {
		if px, ver := editor.pixels(); px != nil {
			return px, ver
		}
		return basePixels()
	}
	hasPicture := func() bool {
		px, _ := currentPixels()
		return px != nil || currentVector() != nil
	}

	stagePad := func() core.Points {
		if fullscreen.Get() {
			return 0
		}
		return uiPt(lightboxStagePad)
	}
	zoom := a.newLightboxZoom(cx, viewer.stageRef, basePixels, stagePad,
		func() bool {
			return !editor.editing.GetUntracked() && !fullscreen.GetUntracked() && viewer.atRest()
		},
	)

	saveEditedImage := func() {
		img := editor.image()
		if img == nil {
			editor.reset()
			return
		}
		t := a.lightbox.Get()
		if t == nil {
			editor.reset()
			return
		}
		if t.UploadID > 0 {
			newPath, err := a.replaceUploadWithEditedImage(t.UploadID, img)
			if err != nil {
				a.showErrorToast(err, locales.ModalEditSaveFailed(cx, formatMatrixError(locales.For(cx), err)))
				return
			}
			next := *t
			next.LocalPath = newPath
			editor.reset()
			a.lightbox.Set(&next)
			a.showToast(locales.ModalUpdatedImage(cx))
			return
		}
		editedBytes, editedMIME, err := mediacodec.Encode(img, mediacodec.PurposeEdited)
		if err != nil {
			a.showToast(locales.ModalEncodeImageFailed(cx))
			return
		}
		editedExt := mediacodec.ExtFor(editedMIME)
		name := t.Filename
		if name == "" {
			name = "edited-image" + editedExt
		} else if ext := filepath.Ext(name); strings.ToLower(ext) != editedExt {
			name = strings.TrimSuffix(name, ext) + editedExt
		}
		editedRGBA := cloneRGBA(img)
		dataKey := editor.nextDataKey()
		next := *t
		next.MXC = ""
		next.Thumb = media.Ref{}
		next.EncFile = nil
		next.LocalPath = ""
		next.Data = editedBytes
		next.DataKey = dataKey
		next.MIME = editedMIME
		next.Filename = name
		next.EventID = ""
		next.SenderName = ""
		next.SenderAbbr = ""
		next.SenderAvatarMXC = ""
		next.SenderColorIdx = 0
		next.Timestamp = time.Time{}
		next.Caption = ""
		next.FormattedCaption = ""
		dataRes.Mutate(lightboxPixels{key: dataKey, img: editedRGBA})
		editor.reset()
		viewer.resetTransform()
		a.lightbox.Set(&next)
	}

	dlState := func() (downloadItem, bool) {
		t := a.lightbox.Get()
		if t == nil || t.MXC == "" {
			return downloadItem{}, false
		}
		return a.downloadForMXC(t.MXC)
	}

	copyingImage := core.NewSignal(cx, false)

	copyImage := func() {
		t := a.lightbox.Get()
		if t == nil || copyingImage.GetUntracked() {
			return
		}
		if len(t.Data) > 0 {
			imgBytes, isSVG, err := normalizeClipboardImageBytes(t.Data, t.MIME)
			if err != nil {
				a.showErrorToast(err, locales.AttachCopyImageFailed(cx, formatMatrixError(locales.For(cx), err)))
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
			return
		}
		if t.LocalPath == "" && t.MXC == "" {
			return
		}
		a.copyImageToClipboard(
			cx,
			t.LocalPath,
			t.MXC,
			t.EncFile,
			t.MIME,
			func() { copyingImage.Set(true) },
			func() { copyingImage.Set(false) },
		)
	}

	sendingImage := core.NewSignal(cx, false)

	sendImageToComposer := func() {
		t := a.lightbox.Get()
		if t == nil || t.IsVideo || t.UploadID != 0 || t.ReadOnly || sendingImage.GetUntracked() {
			return
		}
		rid := t.RoomID
		if rid == "" {
			rid = a.selectedRoom.Get()
		}
		if rid == "" || !a.canComposeIn(rid) {
			return
		}
		name := t.Filename
		if name == "" {
			name = "image.png"
		}
		mime := t.MIME
		if mime == "" {
			mime = "image/png"
		}
		stageBytes := func(data []byte, fileName, fileMIME string) {
			if len(data) == 0 {
				return
			}
			if fileMIME == "" {
				fileMIME = "image/png"
			}
			editor.reset()
			viewer.resetTransform()
			a.lightbox.Set(nil)
			a.enqueuePastedFiles(composerTarget{Room: rid}, []core.PastedFile{{
				Name: fileName,
				MIME: fileMIME,
				Data: data,
			}})
			a.showToast(locales.ModalAddedImageToComposer(cx))
		}
		if len(t.Data) > 0 {
			stageBytes(t.Data, name, mime)
			return
		}
		if t.LocalPath != "" {
			localPath := t.LocalPath
			sendingImage.Set(true)
			go func() {
				data, err := os.ReadFile(localPath)
				cx.Post(func() {
					sendingImage.Set(false)
					if err != nil {
						a.showErrorToast(err, locales.ModalEditSaveFailed(cx, formatMatrixError(locales.For(cx), err)))
						return
					}
					stageBytes(data, name, mime)
				})
			}()
			return
		}
		if t.MXC != "" && a.matrix != nil {
			mxc, encFile := t.MXC, t.EncFile
			svc := a.matrix
			sendingImage.Set(true)
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				raw, fetchedMIME, err := svc.Media().FetchOriginalBytes(ctx, mxc, encFile)
				if fetchedMIME == "" {
					fetchedMIME = mime
				}
				cx.Post(func() {
					sendingImage.Set(false)
					if err != nil {
						a.showErrorToast(err, locales.ModalEditSaveFailed(cx, formatMatrixError(locales.For(cx), err)))
						return
					}
					stageBytes(raw, name, fetchedMIME)
				})
			}()
			return
		}
		if px, _ := basePixels(); px != nil {
			data, mimeType, err := mediacodec.Encode(px, mediacodec.PurposeClipboard)
			if err != nil {
				a.showToast(locales.ModalEncodeImageFailed(cx))
				return
			}
			stageBytes(data, name, mimeType)
		}
	}

	saveOrReveal := func() {
		t := a.lightbox.Get()
		if t == nil {
			return
		}
		name := t.Filename
		if name == "" {
			name = t.Caption
		}
		if name == "" && t.IsVideo {
			name = "video"
		} else if name == "" {
			name = "image.png"
		}
		if isMobilePlatform(cx) {
			a.saveLightboxMobile(cx, t, name)
			return
		}
		if t.MXC == "" {
			if len(t.Data) > 0 {
				cx.SaveFile(core.SaveOptions{Name: name, Data: t.Data}, func(saved bool, path string, err error) {
					a.showSaveResult(cx, saved, path, name, err)
				})
				return
			}
			if t.LocalPath == "" {
				return
			}
			localPath := t.LocalPath
			go func() {
				data, err := os.ReadFile(localPath)
				if err != nil {
					cx.Post(func() {
						a.showErrorToast(err, locales.ModalEditSaveFailed(cx, formatMatrixError(locales.For(cx), err)))
					})
					return
				}
				cx.Post(func() {
					cx.SaveFile(core.SaveOptions{Name: name, Data: data}, func(saved bool, path string, err error) {
						a.showSaveResult(cx, saved, path, name, err)
					})
				})
			}()
			return
		}
		a.downloadOrRevealAttachment(cx, lightboxMessage(t, name))
	}

	lightboxMsg := func() *state.Message {
		t := a.lightbox.Get()
		if t == nil || t.MXC == "" {
			return nil
		}
		return lightboxMessage(t, t.Filename)
	}

	// openExternally answers a video the player refused: open the saved
	// copy, or save one first.
	openExternally := func() {
		m := lightboxMsg()
		if dl, ok := a.savedAttachment(m); ok {
			a.activateSavedDownload(cx, dl)
			return
		}
		saveOrReveal()
	}

	// Resolve previous/next items from either a custom gallery or the room timeline.
	lightboxNav := func() (prev, next *lightboxTarget) {
		t := a.lightbox.Get()
		if t == nil || editor.editing.Get() {
			return nil, nil
		}
		if len(t.Gallery) > 0 {
			if t.GalleryIndex > 0 {
				prev = t.Gallery[t.GalleryIndex-1]
			}
			if t.GalleryIndex+1 < len(t.Gallery) {
				next = t.Gallery[t.GalleryIndex+1]
			}
			return prev, next
		}
		if t.LocalPath != "" || len(t.Data) > 0 || t.RoomID == "" {
			return nil, nil
		}
		_ = a.rev.Get()
		var imgs []*state.Message
		a.store.WithRLock(func(st *state.Store) {
			for _, m := range st.ActiveTimelineLocked(t.RoomID) {
				if isViewerMessage(m) {
					imgs = append(imgs, m)
				}
			}
		})
		idx := -1
		for i, m := range imgs {
			if t.EventID != "" && m.EventID == t.EventID {
				idx = i
				break
			}
		}
		if idx < 0 {
			for i, m := range imgs {
				if m.MediaMXC == t.MXC {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			return nil, nil
		}
		if idx > 0 {
			prev = lightboxTargetFromMessage(imgs[idx-1])
		}
		if idx+1 < len(imgs) {
			next = lightboxTargetFromMessage(imgs[idx+1])
		}
		return prev, next
	}

	neighbors := core.NewSignal(cx, lightboxNeighbors{})
	showTarget := func(target *lightboxTarget) {
		if target == nil {
			return
		}
		editor.reset()
		viewer.resetTransform()
		a.lightbox.Set(target)
		prev, next := lightboxNav()
		neighbors.Set(lightboxNeighbors{prev: prev, next: next})
	}
	viewer.bind(
		func() (prev, next *lightboxTarget) {
			n := neighbors.GetUntracked()
			return n.prev, n.next
		},
		showTarget,
		func() bool { return editor.editing.GetUntracked() },
	)
	cx.Effect(func() {
		busy := viewer.busy()
		prev, next := lightboxNav()
		if busy {
			return
		}
		cur := neighbors.GetUntracked()
		if cur.prev != prev || cur.next != next {
			neighbors.Set(lightboxNeighbors{prev: prev, next: next})
		}
	})
	// Hold loading indicators until a swipe has settled and the load has
	// outlasted a short delay, so cached originals do not flash a progress ring.
	origProgressVisible := delayedIndicator(cx, func() bool {
		return !viewer.busy() && origRes.Loading() && hasPicture()
	})
	loadingVisible := delayedIndicator(cx, func() bool {
		return !viewer.busy() && !hasPicture() && pictureErr() == nil && isMediaLoading()
	})

	const fsResizeRetargetWindow = 400 * time.Millisecond
	stopResizeAnimation := func() {
		if stopRetarget != nil {
			stopRetarget()
			stopRetarget = nil
		}
	}
	animateFullscreenToggle := func() {
		stopResizeAnimation()
		// The button or shortcut scope disappears as soon as the layout switches.
		cx.Run(func() {
			stopRetarget = cx.AfterFunc(fsResizeRetargetWindow, func() { stopRetarget = nil })
		})
		cx.AnimateLayout(core.LayoutAnimation{
			Create: &lightboxFullscreenCreate,
			Update: &lightboxFullscreenSpring,
			Delete: &lightboxFullscreenDelete,
		})
	}

	enterFullscreen := func() {
		if a.lightbox.GetUntracked() == nil || editor.editing.GetUntracked() || fullscreen.GetUntracked() {
			return
		}
		animateFullscreenToggle()
		fullscreen.Set(true)
		if desktop.CanFullScreen(cx) && !desktop.FullScreen(cx) {
			enteredOSFullScreen = true
			sawOSFullScreen = false
			desktop.SetFullScreen(cx, true)
		}
	}

	exitFullscreenAnimated := func(animate bool) {
		if animate && fullscreen.GetUntracked() {
			animateFullscreenToggle()
		} else {
			stopResizeAnimation()
		}
		fullscreen.Set(false)
		if enteredOSFullScreen {
			enteredOSFullScreen = false
			sawOSFullScreen = false
			desktop.SetFullScreen(cx, false)
		}
	}
	exitFullscreen := func() { exitFullscreenAnimated(true) }

	toggleFullscreen := func() {
		if fullscreen.GetUntracked() {
			exitFullscreen()
			return
		}
		enterFullscreen()
	}
	videoCtrl.toggleFullscreen = toggleFullscreen
	cx.Effect(func() {
		if a.lightbox.Get() == nil || !fullscreen.Get() {
			videoCtrl.chromeHovered.Set(false)
		}
	})
	floatingChromeVisible := func() bool {
		if !fullscreen.Get() || !isVideo() {
			return true
		}
		return videoCtrl.controlsVisible.Get()
	}

	desktop.OnFullScreenError(cx, func(error) {
		enteredOSFullScreen = false
		sawOSFullScreen = false
	})

	// Sync lightbox fullscreen when the user or WM leaves OS fullscreen externally.
	cx.Effect(func() {
		osFS := desktop.FullScreen(cx)
		if !fullscreen.GetUntracked() {
			return
		}
		if osFS {
			sawOSFullScreen = true
			return
		}
		if enteredOSFullScreen && sawOSFullScreen {
			enteredOSFullScreen = false
			sawOSFullScreen = false
			animateFullscreenToggle()
			fullscreen.Set(false)
		}
	})

	// Retarget the running fullscreen spring smoothly when the async OS window resize arrives.
	lastWinSize := cx.Env().Window()
	cx.Effect(func() {
		win := cx.Env().Window()
		if win == lastWinSize {
			return
		}
		lastWinSize = win
		if a.lightbox.GetUntracked() != nil && stopRetarget != nil {
			cx.AnimateLayout(core.LayoutAnimation{Update: &lightboxFullscreenSpring})
		}
	})

	// Restore OS fullscreen and release cached caption doc when lightbox closes.
	cx.Effect(func() {
		if a.lightbox.Get() == nil {
			exitFullscreenAnimated(false)
			captionCachedReady = false
			captionCachedSrc = ""
			captionCachedDoc = textview.Document{}
		}
	})

	cx.Cleanup(func() {
		if enteredOSFullScreen {
			enteredOSFullScreen = false
			sawOSFullScreen = false
			desktop.SetFullScreen(cx, false)
		}
	})

	closeLightbox := func() {
		viewer.cancel()
		zoom.shrink(cx)
		exitFullscreenAnimated(false)
		editor.reset()
		viewer.resetTransform()
		a.lightbox.Set(nil)
	}

	enterEditMode := func() {
		px, _ := basePixels()
		if px == nil {
			return
		}
		viewer.cancel()
		viewer.resetTransform()
		editor.begin(px)
	}

	stagePan := func(ev core.PanEvent) {
		if editor.active() {
			editor.onPan(ev)
			return
		}
		viewer.onPan(ev)
	}
	stagePinch := func(ev core.GestureEvent) {
		viewer.onPinch(ev)
	}
	stageWheel := func(ev core.WheelEvent) bool {
		return viewer.onWheel(ev)
	}

	return a.adwPopup(cx, adwPopupSpec{
		Open: func() bool { return a.lightbox.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeLightbox()
			}
		},
		OnBack: func() bool {
			if fullscreen.GetUntracked() {
				exitFullscreen()
				return true
			}
			if editor.editing.GetUntracked() {
				editor.reset()
				return true
			}
			return false
		},
		LabelFunc: func() string {
			if isVideo() {
				return locales.ModalVideoPlayer(cx)
			}
			return locales.ModalImagePreview(cx)
		},
		TitleFunc: func() string {
			if t := a.lightbox.Get(); t != nil && t.Caption != "" {
				return formatRoomSubtitle(t.Caption)
			}
			if isVideo() {
				return locales.PreviewVideo(cx)
			}
			return locales.ModalImageTitle(cx)
		},
		SizeFunc:         lightboxSize,
		FullScreen:       fullscreen.Get,
		MobileFullScreen: true,
		Zoom:             func() bool { return a.lightboxOrigin != nil && a.lightboxOrigin.Get() != nil },
		Layer:            []core.Node{zoom.Layer()},
		OnClosed:         zoom.closed,
		HeaderExtra: []core.Node{
			// Edit button (enters crop / draw / rotate editor)
			core.Show{
				When: func() bool {
					t := a.lightbox.Get()
					if editor.editing.Get() || t == nil || t.ReadOnly {
						return false
					}
					px, _ := basePixels()
					return px != nil
				},
				Then: func(cx *core.Scope) core.Node {
					return a.adwIconButtonFunc(cx, lucide.Pencil, func() string { return locales.ModalEditImage(cx) }, nil, enterEditMode)
				},
			},
			// Mobile uses the stage's pinch gesture instead of toolbar zoom controls.
			core.Show{
				When: func() bool { return !isVideo() && !isMobilePlatform(cx) },
				Then: func(cx *core.Scope) core.Node {
					return core.Group{
						a.adwIconButtonFunc(cx, lucide.ZoomOut, func() string { return locales.ModalZoomOut(cx) }, nil, func() {
							viewer.setZoom(viewer.scale.Get()/1.35, nil, true)
						}),
						// Live zoom readout (click to reset to 100%)
						core.View{
							LabelFunc: func() string { return locales.ModalResetZoom(cx) },
							Tooltip:   a.tooltipFunc(func() string { return locales.ModalResetZoom(cx) }),
							OnPress:   func(core.PressEvent) { viewer.setZoom(1.0, nil, true) },
							StyleFunc: func() core.Style {
								p := a.roles()
								return core.Style{
									Height:         core.Pt(uiPt(28)),
									Padding:        edgesXY(uiPt(8), 0),
									CornerRadius:   uiPt(7),
									AlignItems:     core.AlignCenter,
									JustifyContent: core.JustifyCenter,
									Hover:          &core.Style{Background: p.Hover},
								}
							},
							Children: []core.Node{
								core.Text{
									ContentFunc: func() string {
										pct := int(math.Round(float64(viewer.scale.Get()) * 100))
										if pct < 100 {
											pct = 100
										}
										return fmt.Sprintf("%d%%", pct)
									},
									StyleFunc: func() core.Style {
										return core.Style{
											FontSize:   uiPt(12),
											FontWeight: core.FontWeightMedium,
											Color:      a.roles().TextSecondary,
										}
									},
								},
							},
						},
						// Zoom in
						a.adwIconButtonFunc(cx, lucide.ZoomIn, func() string { return locales.ModalZoomIn(cx) }, nil, func() {
							viewer.setZoom(viewer.scale.Get()*1.35, nil, true)
						}),
					}
				},
			},
			// Refresh / retry media button (hidden while editing or for in-memory bytes)
			core.Show{
				When: func() bool {
					t := a.lightbox.Get()
					return !editor.editing.Get() && t != nil && (t.LocalPath != "" || t.MXC != "")
				},
				Then: func(cx *core.Scope) core.Node {
					return core.Show{
						When: isMediaLoading,
						Then: func(cx *core.Scope) core.Node {
							return adwRowTrailingIcon(nsui.Spinner{
								Size:      uiPt(15),
								LineWidth: uiPt(2),
								Tint:      func() core.Color { return a.roles().Accent },
							})
						},
						Else: func(cx *core.Scope) core.Node {
							return a.adwIconButtonFunc(cx, lucide.RefreshCw, func() string { return locales.ModalRefreshMedia(cx) }, nil, refreshMedia)
						},
					}
				},
			},
			// Copy image to clipboard button (hidden while editing)
			core.Show{
				When: func() bool {
					t := a.lightbox.Get()
					return !editor.editing.Get() && t != nil && (t.LocalPath != "" || t.MXC != "" || len(t.Data) > 0)
				},
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						LabelFunc: func() string { return locales.AttachCopyImage(cx) },
						Tooltip:   a.tooltipFunc(func() string { return locales.AttachCopyImage(cx) }),
						OnPress:   func(core.PressEvent) { copyImage() },
						StyleFunc: func() core.Style {
							return core.Style{
								Width:          core.Pt(uiPt(32)),
								Height:         core.Pt(uiPt(32)),
								CornerRadius:   uiPt(7),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
								Hover:          &core.Style{Background: a.roles().Hover},
							}
						},
						Children: []core.Node{
							core.Show{
								When: copyingImage.Get,
								Then: func(cx *core.Scope) core.Node {
									return nsui.Spinner{
										Size:      uiPt(15),
										LineWidth: uiPt(2),
										Tint:      func() core.Color { return a.roles().Accent },
									}
								},
								Else: func(cx *core.Scope) core.Node {
									return core.Icon{
										SVG: lucide.Copy(),
										StyleFunc: func() core.Style {
											return core.Style{FontSize: uiPt(16), Color: a.roles().TextSecondary}
										},
									}
								},
							},
						},
					}
				},
			},
			// Save / Show in folder button (hidden while editing or previewing a pending upload)
			core.Show{
				When: func() bool {
					t := a.lightbox.Get()
					return !editor.editing.Get() && t != nil && (t.MXC != "" || ((t.LocalPath != "" || len(t.Data) > 0) && t.UploadID == 0))
				},
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						LabelFunc: func() string {
							if dl, ok := dlState(); ok {
								if dl.Status == downloadDone && dl.Path != "" && !isMobilePlatform(cx) {
									return locales.DlShowInFolderLower(cx)
								}
								if dl.Status == downloadActive {
									if isVideo() {
										return locales.ModalSavingVideo(cx)
									}
									return locales.ModalSavingImage(cx)
								}
							}
							if isVideo() {
								return locales.ModalSaveVideo(cx)
							}
							return locales.ModalSaveImage(cx)
						},
						Tooltip: a.tooltipFunc(func() string {
							if dl, ok := dlState(); ok {
								if dl.Status == downloadDone && dl.Path != "" && !isMobilePlatform(cx) {
									return locales.DlShowInFolderLower(cx)
								}
								if dl.Status == downloadActive {
									return locales.AttachDownloading(cx)
								}
							}
							if isVideo() {
								return locales.ModalSaveVideo(cx)
							}
							return locales.ModalSaveImage(cx)
						}),
						OnPress: func(core.PressEvent) { saveOrReveal() },
						StyleFunc: func() core.Style {
							return core.Style{
								Width:          core.Pt(uiPt(32)),
								Height:         core.Pt(uiPt(32)),
								CornerRadius:   uiPt(7),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
								Hover:          &core.Style{Background: a.roles().Hover},
							}
						},
						Children: []core.Node{
							core.Show{
								When: func() bool {
									dl, ok := dlState()
									return ok && dl.Status == downloadActive
								},
								Then: func(cx *core.Scope) core.Node {
									return nsui.ProgressRing{
										Value: func() float32 {
											dl, _ := dlState()
											return dl.progressPct()
										},
										Indeterminate: func() bool {
											dl, _ := dlState()
											return dl.Total <= 0
										},
										Size:      uiPt(17),
										LineWidth: uiPt(2.2),
										Tint:      func() core.Color { return a.roles().Accent },
									}
								},
								Else: func(cx *core.Scope) core.Node {
									return core.Icon{
										SVGFunc: func() *core.SVG {
											if dl, ok := dlState(); ok && dl.Status == downloadDone && dl.Path != "" && !isMobilePlatform(cx) {
												return lucide.Check()
											}
											return lucide.Download()
										},
										StyleFunc: func() core.Style {
											p := a.roles()
											c := p.TextSecondary
											if dl, ok := dlState(); ok && dl.Status == downloadDone && dl.Path != "" && !isMobilePlatform(cx) {
												c = p.Success
											}
											return core.Style{FontSize: uiPt(16), Color: c}
										},
									}
								},
							},
						},
					}
				},
			},
			// Send image to composer button (hidden while editing, for videos, pending uploads, or read-only rooms)
			core.Show{
				When: func() bool {
					t := a.lightbox.Get()
					if editor.editing.Get() || isVideo() || t == nil || t.UploadID != 0 || t.ReadOnly {
						return false
					}
					rid := t.RoomID
					if rid == "" {
						rid = a.selectedRoom.Get()
					}
					if rid == "" || !a.canComposeIn(rid) {
						return false
					}
					return len(t.Data) > 0 || t.LocalPath != "" || t.MXC != ""
				},
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						TestID:    "lightbox-send-image",
						LabelFunc: func() string { return locales.ModalSendImage(cx) },
						Tooltip:   a.tooltipFunc(func() string { return locales.ModalSendImage(cx) }),
						OnPress:   func(core.PressEvent) { sendImageToComposer() },
						StyleFunc: func() core.Style {
							return core.Style{
								Width:          core.Pt(uiPt(32)),
								Height:         core.Pt(uiPt(32)),
								CornerRadius:   uiPt(7),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
								Hover:          &core.Style{Background: a.roles().Hover},
							}
						},
						Children: []core.Node{
							core.Show{
								When: sendingImage.Get,
								Then: func(cx *core.Scope) core.Node {
									return nsui.Spinner{
										Size:      uiPt(15),
										LineWidth: uiPt(2),
										Tint:      func() core.Color { return a.roles().Accent },
									}
								},
								Else: func(cx *core.Scope) core.Node {
									return core.Icon{
										SVG: lucide.Send(),
										StyleFunc: func() core.Style {
											return core.Style{FontSize: uiPt(16), Color: a.roles().TextSecondary}
										},
									}
								},
							},
						},
					}
				},
			},
			// File details popover: name, size, resolution and format (hidden while editing)
			core.Show{
				When: func() bool {
					return !editing.Get() && !lightboxMediaDetails(a.lightbox.Get()).empty()
				},
				Then: func(cx *core.Scope) core.Node {
					return a.lightboxDetailsButton(cx, func() mediaDetails { return lightboxMediaDetails(a.lightbox.Get()) }, isVideo)
				},
			},
			// Fullscreen toggle button (hidden while editing)
			core.Show{
				When: func() bool {
					return !editor.editing.Get() && a.lightbox.Get() != nil
				},
				Then: func(cx *core.Scope) core.Node {
					return a.adwIconButtonFunc(cx, lucide.Maximize2, func() string { return locales.ModalEnterFullscreen(cx) }, nil, enterFullscreen)
				},
			},
			// Cancel / Done actions in edit mode (sits in the title bar to the left of Close)
			core.Show{
				When: editor.editing.Get,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        uiPt(6),
							Margin:     core.Edges{Left: uiPt(6)},
						},
						Children: []core.Node{
							a.adwCompactButton(cx, func() string { return locales.CommonCancel(cx) }, adwButtonRegular, editor.reset),
							a.adwCompactButton(cx, func() string { return locales.EditorDone(cx) }, adwButtonSuggested, saveEditedImage),
						},
					}
				},
			},
		},
		Body: []core.Node{
			core.Func(func(modalCx *core.Scope) core.Node {
				modalCx.OnKey("f", toggleFullscreen)
				modalCx.OnKeyWith("f11", core.KeyOptions{When: core.KeyAlways}, toggleFullscreen)
				return core.Show{
					When: fullscreen.Get,
					Then: func(fsCx *core.Scope) core.Node {
						fsCx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, exitFullscreen)
						return nil
					},
				}
			}),
			// Image Editor Toolbar (visible when editing)
			core.Show{
				When: editor.editing.Get,
				Then: func(cx *core.Scope) core.Node {
					return editor.toolbar(cx)
				},
			},
			// Three-page viewer stage with neighbor previews:
			// - One-finger horizontal touch drag between previous/current/next items
			// - Two-finger touchpad & touchscreen pinch zoom (OnPinch)
			// - Mouse drag & touch drag panning when zoomed (OnPan)
			// - Mouse wheel / Ctrl+wheel zoom & two-finger touchpad pan (OnWheel)
			// - Animated double-click to zoom in (2.5x at pointer) / zoom out (1x fit)
			a.adwContextMenu(
				core.Style{
					FlexGrow:  1,
					MinHeight: core.Pt(0),
				},
				nil,
				core.View{
					Style: core.Style{
						FlexGrow:  1,
						MinHeight: core.Pt(0),
						Position:  core.Relative,
					},
					Children: []core.Node{
						core.View{
							TestID:   "lightbox-stage",
							Ref:      viewer.stageRef,
							OnLayout: viewer.onLayout,
							OnTouch:  viewer.onTouch,
							OnPan:    stagePan,
							OnPinch:  stagePinch,
							OnWheel:  stageWheel,
							StyleFunc: func() core.Style {
								return core.Style{
									Width:      core.Pct(100),
									Height:     core.Pct(100),
									Position:   core.Relative,
									Overflow:   core.Hidden,
									Background: a.roles().Rail,
									Cursor:     viewer.cursor(editor.editing.Get()),
								}
							},
							Children: []core.Node{
								viewer.slot(lightboxPagePrev, viewer.neighborPage(cx, func() *lightboxTarget { return neighbors.Get().prev }, stagePad)),
								viewer.slot(lightboxPageCurrent, core.Show{
									When: isVideo,
									Then: func(cx *core.Scope) core.Node {
										return a.videoStage(cx, viewer.onLayout, openExternally, videoCtrl)
									},
									Else: func(cx *core.Scope) core.Node {
										return core.View{
											TestID: "lightbox-image",
											OnPress: func(ev core.PressEvent) {
												if editor.editing.Get() {
													return
												}
												if ev.Clicks == 2 {
													viewer.onDoubleClick(ev.Position)
												}
											},
											StyleFunc: func() core.Style {
												return core.Style{
													Width:          core.Pct(100),
													Height:         core.Pct(100),
													Position:       core.Relative,
													Overflow:       core.Hidden,
													Background:     a.roles().Rail,
													AlignItems:     core.AlignCenter,
													JustifyContent: core.JustifyCenter,
												}
											},
											Children: []core.Node{
												core.View{
													StyleFunc: func() core.Style {
														opacity := core.Alpha(1)
														if zoom.hidden.Get() {
															opacity = core.Alpha(0)
														}
														return core.Style{
															Opacity:        opacity,
															Width:          core.Pct(100),
															Height:         core.Pct(100),
															Position:       core.Relative,
															Padding:        core.All(stagePad()),
															AlignItems:     core.AlignCenter,
															JustifyContent: core.JustifyCenter,
															Animated: &core.AnimatedStyle{
																TranslateX: viewer.animPanX,
																TranslateY: viewer.animPanY,
																Scale:      viewer.animScale,
															},
														}
													},
													Children: []core.Node{
														core.Show{
															When: func() bool { return currentVector() != nil },
															Then: func(cx *core.Scope) core.Node {
																return a.vectorView(currentVector, mediaViewSpec{
																	Fit:   core.Contain,
																	Style: fillBox,
																	Backdrop: func() bool {
																		t := a.lightbox.Get()
																		return t != nil && !t.IsSticker
																	},
																})
															},
															Else: func(cx *core.Scope) core.Node {
																return core.Show{
																	When: func() bool {
																		px, _ := currentPixels()
																		return px != nil
																	},
																	Then: func(cx *core.Scope) core.Node {
																		return core.Image{
																			SourceFunc: func() core.ImageSource {
																				rgba, ver := currentPixels()
																				if rgba == nil {
																					return core.ImageSource{}
																				}
																				return core.ImageSource{Pixels: rgba, Version: ver}
																			},
																			ResizeMode:   core.Contain,
																			FadeDuration: imageFadeDuration(),
																			Style: core.Style{
																				Width:  core.Pct(100),
																				Height: core.Pct(100),
																			},
																		}
																	},
																	Else: func(cx *core.Scope) core.Node {
																		return core.Show{
																			When: func() bool { return pictureErr() != nil },
																			Then: func(cx *core.Scope) core.Node {
																				return core.View{
																					Style: core.Style{AlignItems: core.AlignCenter, Gap: uiPt(12), Padding: core.All(uiPt(24))},
																					Children: []core.Node{
																						a.adwStatusPageFunc(cx, lucide.ImageOff, func() string { return locales.ModalImageFailed(cx) }, func() string {
																							return formatMatrixError(locales.For(cx), pictureErr())
																						}),
																						a.adwCompactButton(cx, func() string { return locales.CommonRetry(cx) }, adwButtonRegular, refreshMedia),
																					},
																				}
																			},
																			Else: func(*core.Scope) core.Node {
																				return core.Show{
																					When: loadingVisible,
																					Then: func(*core.Scope) core.Node {
																						return a.mediaProgressRing(origProgress.Get, uiPt(28), uiPt(2.5), func() core.Color { return a.roles().Accent })
																					},
																				}
																			},
																		}
																	},
																}
															},
														},
														// Determinate progress ring overlay while the original image downloads over a cached thumbnail.
														core.Show{
															When: origProgressVisible,
															Then: func(*core.Scope) core.Node {
																return core.View{
																	TestID: "lightbox-original-progress",
																	StyleFunc: func() core.Style {
																		p := a.roles()
																		return core.Style{
																			Position:       core.Absolute,
																			Width:          core.Pt(uiPt(44)),
																			Height:         core.Pt(uiPt(44)),
																			CornerRadius:   uiPt(999),
																			Background:     p.Popover,
																			BorderWidth:    1,
																			BorderColor:    p.Border,
																			AlignItems:     core.AlignCenter,
																			JustifyContent: core.JustifyCenter,
																			PointerEvents:  core.PointerEventsNone,
																		}
																	},
																	Children: []core.Node{
																		a.mediaProgressRing(origProgress.Get, uiPt(24), uiPt(2.5), func() core.Color { return a.roles().Accent }),
																	},
																}
															},
														},
														// Crop selection frame overlay (inside transformed container so it zooms/pans with the image)
														core.Show{
															When: func() bool {
																return editor.editing.Get() && editor.activeTool.Get() == editorToolCrop && editor.cropActive.Get()
															},
															Then: func(*core.Scope) core.Node {
																return core.View{
																	PointerEvents: core.PointerEventsNone,
																	StyleFunc: func() core.Style {
																		cr := editor.cropRectStage.Get()
																		return core.Style{
																			Position:    core.Absolute,
																			Left:        core.Pt(cr.Origin.X),
																			Top:         core.Pt(cr.Origin.Y),
																			Width:       core.Pt(cr.Size.Width),
																			Height:      core.Pt(cr.Size.Height),
																			BorderWidth: uiPt(2),
																			BorderColor: a.roles().Accent,
																			Background:  a.roles().Accent.Faded(0.14),
																		}
																	},
																}
															},
														},
													},
												},
											},
										}
									},
								}),
								viewer.slot(lightboxPageNext, viewer.neighborPage(cx, func() *lightboxTarget { return neighbors.Get().next }, stagePad)),
							},
						},
						// Left middle edge navigation button (Previous item)
						core.Show{
							When: func() bool {
								return neighbors.Get().prev != nil
							},
							Then: func(cx *core.Scope) core.Node {
								return core.View{
									LabelFunc:    func() string { return locales.ModalPrevMedia(cx) },
									Tooltip:      a.tooltipFunc(func() string { return locales.ModalPrevMedia(cx) }),
									OnMouseEnter: func(core.MouseEvent) { videoCtrl.chromeHovered.Set(true) },
									OnMouseLeave: func(core.MouseEvent) { videoCtrl.chromeHovered.Set(false) },
									OnPress: func(core.PressEvent) {
										viewer.goTo(neighbors.Get().prev)
									},
									StyleFunc: func() core.Style {
										p := a.roles()
										op := core.Alpha(1)
										pe := core.PointerEventsAuto
										if !floatingChromeVisible() {
											op = core.Alpha(0)
											pe = core.PointerEventsNone
										}
										return core.Style{
											Position:       core.Absolute,
											Left:           core.Pt(uiPt(12)),
											Top:            core.Pct(50),
											Transform:      core.Transform{TranslateY: uiPt(-18)},
											ZIndex:         10,
											Width:          core.Pt(uiPt(36)),
											Height:         core.Pt(uiPt(36)),
											CornerRadius:   uiPt(999),
											Background:     p.Popover,
											BorderWidth:    1,
											BorderColor:    p.Border,
											Shadows:        []core.BoxShadow{{Offset: core.Point{Y: uiPt(2)}, Blur: uiPt(8), Color: p.Shadow}},
											AlignItems:     core.AlignCenter,
											JustifyContent: core.JustifyCenter,
											Opacity:        op,
											PointerEvents:  pe,
											Hover:          &core.Style{Background: p.Fill},
											Transition: core.Transition{
												Duration:   180 * time.Millisecond,
												Easing:     snappyCurve,
												Properties: core.TransitionOpacity | core.TransitionBackground,
											},
										}
									},
									Children: []core.Node{
										core.Icon{
											SVG: lucide.ChevronLeft(),
											StyleFunc: func() core.Style {
												return core.Style{FontSize: uiPt(18), Color: a.roles().Text}
											},
										},
									},
								}
							},
						},
						// Right middle edge navigation button (Next item)
						core.Show{
							When: func() bool {
								return neighbors.Get().next != nil
							},
							Then: func(cx *core.Scope) core.Node {
								return core.View{
									LabelFunc:    func() string { return locales.ModalNextMedia(cx) },
									Tooltip:      a.tooltipFunc(func() string { return locales.ModalNextMedia(cx) }),
									OnMouseEnter: func(core.MouseEvent) { videoCtrl.chromeHovered.Set(true) },
									OnMouseLeave: func(core.MouseEvent) { videoCtrl.chromeHovered.Set(false) },
									OnPress: func(core.PressEvent) {
										viewer.goTo(neighbors.Get().next)
									},
									StyleFunc: func() core.Style {
										p := a.roles()
										op := core.Alpha(1)
										pe := core.PointerEventsAuto
										if !floatingChromeVisible() {
											op = core.Alpha(0)
											pe = core.PointerEventsNone
										}
										return core.Style{
											Position:       core.Absolute,
											Right:          core.Pt(uiPt(12)),
											Top:            core.Pct(50),
											Transform:      core.Transform{TranslateY: uiPt(-18)},
											ZIndex:         10,
											Width:          core.Pt(uiPt(36)),
											Height:         core.Pt(uiPt(36)),
											CornerRadius:   uiPt(999),
											Background:     p.Popover,
											BorderWidth:    1,
											BorderColor:    p.Border,
											Shadows:        []core.BoxShadow{{Offset: core.Point{Y: uiPt(2)}, Blur: uiPt(8), Color: p.Shadow}},
											AlignItems:     core.AlignCenter,
											JustifyContent: core.JustifyCenter,
											Opacity:        op,
											PointerEvents:  pe,
											Hover:          &core.Style{Background: p.Fill},
											Transition: core.Transition{
												Duration:   180 * time.Millisecond,
												Easing:     snappyCurve,
												Properties: core.TransitionOpacity | core.TransitionBackground,
											},
										}
									},
									Children: []core.Node{
										core.Icon{
											SVG: lucide.ChevronRight(),
											StyleFunc: func() core.Style {
												return core.Style{FontSize: uiPt(18), Color: a.roles().Text}
											},
										},
									},
								}
							},
						},
						// Top-right floating controls in fullscreen mode
						core.Show{
							When: fullscreen.Get,
							Then: func(cx *core.Scope) core.Node {
								return core.View{
									TestID:       "lightbox-fullscreen-controls",
									OnMouseEnter: func(core.MouseEvent) { videoCtrl.chromeHovered.Set(true) },
									OnMouseLeave: func(core.MouseEvent) { videoCtrl.chromeHovered.Set(false) },
									StyleFunc: func() core.Style {
										op := core.Alpha(1)
										ty := core.Points(0)
										pe := core.PointerEventsAuto
										if !floatingChromeVisible() {
											op = core.Alpha(0)
											ty = uiPt(-6)
											pe = core.PointerEventsNone
										}
										return core.Style{
											Position:      core.Absolute,
											Top:           core.Pt(uiPt(12)),
											Right:         core.Pt(uiPt(12)),
											ZIndex:        20,
											Direction:     core.Row,
											AlignItems:    core.AlignCenter,
											Gap:           uiPt(8),
											Opacity:       op,
											Transform:     core.Transform{TranslateY: ty},
											PointerEvents: pe,
											Transition: core.Transition{
												Duration:   180 * time.Millisecond,
												Easing:     snappyCurve,
												Properties: core.TransitionOpacity | core.TransitionTransform,
											},
										}
									},
									Children: []core.Node{
										core.View{
											TestID:    "lightbox-exit-fullscreen",
											Role:      core.RoleButton,
											LabelFunc: func() string { return locales.ModalExitFullscreen(cx) },
											Tooltip:   a.tooltipFunc(func() string { return locales.ModalExitFullscreen(cx) }),
											OnPress:   func(core.PressEvent) { exitFullscreen() },
											StyleFunc: func() core.Style {
												p := a.roles()
												st := a.mediaOverlaySurfaceStyle(uiPt(8))
												st.Width = core.Pt(uiPt(32))
												st.Height = core.Pt(uiPt(32))
												st.FlexShrink = core.NoShrink
												st.AlignItems = core.AlignCenter
												st.JustifyContent = core.JustifyCenter
												st.Hover = &core.Style{Background: p.Fill}
												st.Active = &core.Style{Background: p.Active}
												return st
											},
											Children: []core.Node{
												core.Icon{
													SVG: lucide.Minimize2(),
													StyleFunc: func() core.Style {
														return core.Style{FontSize: uiPt(15), Color: a.roles().Text}
													},
												},
											},
										},
										a.adwCloseButton(cx, closeLightbox),
									},
								}
							},
						},
					},
				},
				core.Show{
					When: func() bool { return !editor.editing.Get() },
					Then: func(cx *core.Scope) core.Node {
						return core.Show{
							When: fullscreen.Get,
							Then: func(cx *core.Scope) core.Node {
								return a.adwContextMenuItemFunc(lucide.Minimize2, func() string { return locales.ModalExitFullscreen(cx) }, exitFullscreen)
							},
							Else: func(cx *core.Scope) core.Node {
								return a.adwContextMenuItemFunc(lucide.Maximize2, func() string { return locales.ModalEnterFullscreen(cx) }, enterFullscreen)
							},
						}
					},
				},
				a.adwContextMenuItemFunc(lucide.Copy, func() string { return locales.AttachCopyImage(cx) }, copyImage),
				a.attachmentMenuItems(cx, lightboxMsg),
				core.Show{
					When: func() bool { return viewer.scale.Get() > 1.05 },
					Then: func(cx *core.Scope) core.Node {
						return a.adwContextMenuItemFunc(lucide.RotateCcw, func() string { return locales.ModalResetZoomTitle(cx) }, func() {
							viewer.setZoom(1.0, nil, true)
						})
					},
				},
				core.Show{
					When: func() bool { return lightboxCopyName(a.lightbox.Get()) != "" },
					Then: func(cx *core.Scope) core.Node {
						return a.adwContextMenuItemFunc(lucide.Copy, func() string { return locales.AttachCopyFileName(cx) }, func() {
							if name := lightboxCopyName(a.lightbox.Get()); name != "" {
								cx.SetClipboard(name)
								a.showToast(locales.AttachCopiedFileName(cx))
							}
						})
					},
				},
			),
			// Original message bar (without the image) at the bottom of the popup
			core.Show{
				When: func() bool {
					t := a.lightbox.Get()
					return !fullscreen.Get() && t != nil && !t.ReadOnly && t.LocalPath == "" && len(t.Data) == 0 && (t.SenderName != "" || strings.TrimSpace(t.Caption) != "" || strings.TrimSpace(t.FormattedCaption) != "")
				},
				Then: func(cx *core.Scope) core.Node {
					hoveredLink := core.NewSignal(cx, "")
					openSenderDetails := func() {
						if t := a.lightbox.Get(); t != nil && t.Sender != "" {
							a.openUserDetails(cx, t.Sender, t.RoomID)
						}
					}
					jumpToOriginal := func() {
						t := a.lightbox.Get()
						if t == nil || t.EventID == "" {
							return
						}
						rid, eid := t.RoomID, t.EventID
						closeLightbox()
						a.jumpToMessage(rid, eid)
					}
					captionMsg := func() *state.Message {
						t := a.lightbox.Get()
						if t == nil {
							return nil
						}
						return &state.Message{
							EventID:       t.EventID,
							RoomID:        t.RoomID,
							Sender:        t.Sender,
							SenderName:    t.SenderName,
							Body:          strings.TrimSpace(t.Caption),
							FormattedBody: t.FormattedCaption,
						}
					}
					hasCaption := func() bool {
						t := a.lightbox.Get()
						if t == nil {
							return false
						}
						if strings.TrimSpace(t.FormattedCaption) != "" {
							return true
						}
						body := strings.TrimSpace(t.Caption)
						filename := strings.TrimSpace(t.Filename)
						return body != "" && filename != "" && body != filename
					}
					return core.View{
						StyleFunc: func() core.Style {
							p := a.roles()
							align := core.AlignCenter
							if hasCaption() {
								align = core.AlignStart
							}
							return core.Style{
								FlexShrink:  core.NoShrink,
								Direction:   core.Row,
								AlignItems:  align,
								Gap:         uiPt(12),
								Padding:     edgesXY(uiPt(16), uiPt(10)),
								Background:  p.Sidebar,
								Borders:     core.Edges{Top: 1},
								BorderColor: p.Hairline,
							}
						},
						Children: []core.Node{
							core.View{
								OnPress: func(core.PressEvent) { openSenderDetails() },
								Style: core.Style{
									CornerRadius: uiPt(999),
									Cursor:       core.CursorPointer,
									FlexShrink:   core.NoShrink,
									Hover:        &core.Style{Opacity: core.Alpha(0.88)},
								},
								Children: []core.Node{
									a.adwAvatar(
										cx,
										func() id.ContentURIString {
											if t := a.lightbox.Get(); t != nil {
												return t.SenderAvatarMXC
											}
											return ""
										},
										func() string {
											if t := a.lightbox.Get(); t != nil && t.SenderAbbr != "" {
												return t.SenderAbbr
											}
											return "?"
										},
										func() int {
											if t := a.lightbox.Get(); t != nil {
												return t.SenderColorIdx
											}
											return 0
										},
										uiPt(36), uiPt(999), uiPt(14),
									),
								},
							},
							core.View{
								Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: uiPt(2)},
								Children: []core.Node{
									core.View{
										Style: core.Style{
											Direction:  core.Row,
											AlignItems: core.AlignCenter,
											Gap:        uiPt(8),
											MinWidth:   core.Pt(0),
										},
										Children: []core.Node{
											core.View{
												TestID: "lightbox-sender-pill",
												Role:   core.RoleButton,
												LabelFunc: func() string {
													if t := a.lightbox.Get(); t != nil {
														return t.SenderName
													}
													return ""
												},
												OnPress: func(core.PressEvent) { openSenderDetails() },
												StyleFunc: func() core.Style {
													return core.Style{
														FlexShrink:   core.Shrink(1),
														MinWidth:     core.Pt(0),
														CornerRadius: uiPt(4),
														Cursor:       core.CursorPointer,
														Hover:        &core.Style{Opacity: core.Alpha(0.82)},
													}
												},
												Children: []core.Node{
													core.Text{
														ContentFunc: func() string {
															if t := a.lightbox.Get(); t != nil {
																return t.SenderName
															}
															return ""
														},
														MaxLines:      1,
														EllipsizeMode: core.EllipsizeTail,
														StyleFunc: func() core.Style {
															idx := 0
															if t := a.lightbox.Get(); t != nil {
																idx = t.SenderColorIdx
															}
															return core.Style{
																FontSize:   a.chatTextPt(uiPt(14)),
																FontWeight: core.FontWeightBold,
																Color:      a.roles().IdentityColor(idx),
															}
														},
													},
												},
											},
											core.Text{
												ContentFunc: func() string {
													if t := a.lightbox.Get(); t != nil && !t.Timestamp.IsZero() {
														return locales.DateMonthDayTime(cx, t.Timestamp.Local())
													}
													return ""
												},
												MaxLines: 1,
												StyleFunc: func() core.Style {
													return core.Style{
														FontSize:   a.chatTextPt(uiPt(11.5)),
														Color:      a.roles().TextSubtle,
														AutoMargin: core.SideLeft,
														FlexShrink: core.NoShrink,
													}
												},
											},
										},
									},
									core.Show{
										When: hasCaption,
										Then: func(capCx *core.Scope) core.Node {
											return core.Scroll{
												Style: core.Style{MaxHeight: core.Pt(uiPt(88))},
												Children: []core.Node{
													textview.TextView{
														TestID: "lightbox-caption",
														DocumentFunc: func() textview.Document {
															t := a.lightbox.Get()
															if t == nil {
																return textview.Document{}
															}
															formatted := strings.TrimSpace(t.FormattedCaption) != ""
															src := strings.TrimSpace(t.Caption)
															if formatted {
																src = t.FormattedCaption
															}
															p := a.roles()
															if captionCachedReady && captionCachedFormatted == formatted && captionCachedSrc == src && captionCachedBG == p.Sidebar && captionCachedText == p.Text {
																return captionCachedDoc
															}
															if formatted {
																captionCachedDoc = readableDocumentColors(rewriteDocumentLinks(textview.ParseHTML(src)), p.Sidebar, p.Text)
															} else {
																captionCachedDoc = rewriteDocumentLinks(plainTextLinksDocument(src))
															}
															captionCachedReady, captionCachedFormatted, captionCachedSrc = true, formatted, src
															captionCachedBG, captionCachedText = p.Sidebar, p.Text
															return captionCachedDoc
														},
														CustomSpan: func(c textview.Custom) core.Span {
															return a.linkCustomSpan(capCx, c, captionMsg, hoveredLink)
														},
														SpoilerTooltip: func(reason string) core.Node {
															return a.tooltipFunc(func() string { return reason })
														},
														Selectable:        true,
														OpenLinks:         true,
														Highlighter:       captionHighlighter,
														CodeBlockMaxLines: 4,
														StyleOf: func(part textview.Part) core.Style {
															return a.messageTextViewStyle(part, captionMsg(), a.chatTextScaleFactor())
														},
													},
												},
											}
										},
									},
								},
							},
							core.Show{
								When: func() bool {
									t := a.lightbox.Get()
									return t != nil && t.EventID != ""
								},
								Then: func(btnCx *core.Scope) core.Node {
									return a.adwIconButtonFunc(
										btnCx,
										lucide.ArrowUpRight,
										func() string { return locales.ChatJumpToMessage(btnCx) },
										nil,
										jumpToOriginal,
									)
								},
							},
						},
					}
				},
			},
		},
	})
}

// lightboxSize computes a responsive lightbox size that stays comfortably
// bounded on compact/half-screen windows while scaling up on large desktops.
func lightboxSize(win core.Size) (core.Points, core.Points) {
	maxW := max(uiPt(core.Points(240)), win.Width-uiPt(48))
	maxH := max(uiPt(core.Points(200)), win.Height-uiPt(48))
	w := min(uiPt(core.Points(1200)), min(maxW, max(uiPt(core.Points(760)), win.Width*0.72)))
	h := min(uiPt(core.Points(900)), min(maxH, max(uiPt(core.Points(560)), win.Height*0.80)))
	return w, h
}

// lightboxCopyName is what Copy File Name copies for t: its file name, or
// the body that stands for one when the sender gave none, as in the message
// menu. A sticker's body describes the sticker rather than naming a file, so
// a sticker has nothing to copy and the item stays hidden, as it does there.
func lightboxCopyName(t *lightboxTarget) string {
	if t == nil || t.IsSticker {
		return ""
	}
	return cmp.Or(t.Filename, t.Caption)
}

// lightboxMessage is the attachment t shows, saved under name.
func lightboxMessage(t *lightboxTarget, name string) *state.Message {
	return &state.Message{
		RoomID:        t.RoomID,
		MediaMXC:      t.MXC,
		MediaFile:     t.EncFile,
		MediaFilename: name,
		Body:          name,
		MediaMime:     t.MIME,
		MediaSize:     t.Size,
	}
}
