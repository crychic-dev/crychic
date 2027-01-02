// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/state"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/lightbox"
	"crychic/internal/ui/mediaview"
)

const imagePackActionTimeout = 30 * time.Second

type imagePackPendingKey struct {
	service  backend.Service
	roomID   id.RoomID
	stateKey string
}

func (s *settingsState) discoveredPackBusy(pack mxmodel.ImagePackSubscription) bool {
	return s.app.imagePackSubscriptionBusy(pack)
}

func (a *App) imagePackSubscriptionBusy(pack mxmodel.ImagePackSubscription) bool {
	pending := a.imagePackSubscriptionsPending
	return pending != nil && pending.Get(imagePackPendingKey{a.matrix, pack.RoomID, pack.StateKey})
}

type imagePackPreviewTarget struct {
	roomID   id.RoomID
	stateKey string
	name     string
}

func (s *settingsState) showPackPreview() bool {
	return s.activeSection() == "stickers" && s.previewPack.Get() != nil
}

type imagePackSource struct {
	service  backend.Service
	revision uint64
}

func (a *App) imagePackSource() imagePackSource {
	a.observeService()
	if a.matrix == nil {
		return imagePackSource{}
	}
	return imagePackSource{a.matrix, a.matrix.ImagePackDiscoveryRevision()}
}

func imagePackList[T comparable](cx *core.Scope, source func() imagePackSource, load func(backend.Service, context.Context) []T) func() []T {
	key := core.NewMemo(cx, source)
	type result struct {
		service backend.Service
		items   []T
	}
	list := core.NewResource(cx, func() (imagePackSource, bool) {
		k := key.Get()
		return k, k.service != nil
	}, func(ctx context.Context, k imagePackSource, _ core.ResourceInfo) (result, error) {
		return result{k.service, load(k.service, ctx)}, nil
	})
	return core.NewMemoFunc(cx, func() []T {
		r, ok := list.Get()
		if !ok || r.service != key.Get().service {
			return nil
		}
		return r.items
	}, slices.Equal).Get
}

func (a *App) personalImageSource() imagePackSource {
	// Personal account data can change without a room pack discovery revision.
	if a.serviceRev == nil {
		return a.imagePackSource()
	}
	return imagePackSource{a.matrix, a.serviceRev.Get()}
}

func (s *settingsState) stickersPage(cx *core.Scope) core.Node {
	tab := s.stickersTab
	return core.View{
		Style: core.Style{
			FlexGrow:  1,
			MinHeight: core.Pt(0),
			MaxWidth:  core.Pt(kit.Pt(cx, 560)),
			Width:     core.Pct(100),
			AlignSelf: core.AlignCenter,
			Padding:   core.Edges{Left: kit.Pt(cx, 20), Top: kit.Pt(cx, 4), Right: kit.Pt(cx, 20), Bottom: kit.Pt(cx, 16)},
			Gap:       kit.Pt(cx, 12),
		},
		Children: []core.Node{
			kit.ToggleGroup(cx,
				kit.ToggleOption{
					LabelFunc: func() string { return locales.ImagePackTabSubscribed(cx) },
					Active:    func() bool { return tab.Get() == "subscribed" },
					OnPress:   func() { tab.Set("subscribed") },
				},
				kit.ToggleOption{
					LabelFunc: func() string { return locales.ImagePackTabDiscover(cx) },
					Active:    func() bool { return tab.Get() == "discover" },
					OnPress:   func() { tab.Set("discover") },
				},
				kit.ToggleOption{
					LabelFunc: func() string { return locales.ImagePackTabPersonal(cx) },
					Active:    func() bool { return tab.Get() == "personal" },
					OnPress:   func() { tab.Set("personal") },
				},
			),
			core.Show{
				When: func() bool { return tab.Get() == "subscribed" },
				Then: func(cx *core.Scope) core.Node {
					subs := imagePackList(cx, s.app.imagePackSource, backend.Service.ImagePackSubscriptions)
					return core.Scroll{
						TestID: "settings-scroll-stickers-subscribed",
						Style:  core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
						Children: []core.Node{
							core.Dynamic(func(cx *core.Scope) core.Node {
								packs := subs()
								if len(packs) == 0 {
									return kit.StatusPage(cx, lucide.Sticker, func() string { return locales.StickerSubscriptionsEmpty(cx) }, func() string { return locales.StickerSubscriptionsHint(cx) })
								}
								rows := make([]core.Node, 0, len(packs))
								for _, pk := range packs {
									pack := pk
									rows = append(rows, s.app.subscribedPackRow(cx, pack, func() {
										cp := pack
										s.previewPack.Set(&cp)
									}))
								}
								return kit.BoxedList(cx, rows...)
							}),
						},
					}
				},
			},
			core.Show{
				When: func() bool { return tab.Get() == "discover" },
				Then: s.discoverPacksPage,
			},
			core.Show{
				When: func() bool { return tab.Get() == "personal" },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Gap: kit.Pt(cx, 10)},
						Children: []core.Node{
							kit.BoxedList(cx,
								kit.ActionRow(
									cx,
									func() string { return locales.PersonalImageAdd(cx) },
									nil,
									kit.RowTrailingIcon(cx, core.Icon{
										SVG:   lucide.Plus(),
										Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextSecondary},
									}),
									s.pickPersonalImage,
								),
							),
							s.app.imagePackItemsView(
								cx,
								"personal-sticker-list",
								func() string { return locales.ImagePackPersonalEmpty(cx) },
								imagePackList(cx, s.app.personalImageSource, backend.Service.PersonalImages),
								func(item state.CustomEmoji, done func(error)) {
									s.app.removePersonalImage(cx, item.Shortcode, done)
								},
							),
						},
					}
				},
			},
		},
	}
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

func (a *App) imagePackRowThumb(cx *core.Scope, pack mxmodel.ImagePackSubscription) core.Node {
	preview := a.mediaSource().Track(cx, func() mxmedia.Ref {
		return mxmedia.Ref{MXC: pack.AvatarMXC, Use: mxmedia.Inline, Size: kit.StickerThumbEdge}
	}, nil)
	return core.View{
		StyleFunc: func() core.Style {
			bg := core.Transparent
			if preview.Current() == nil {
				bg = theme.ColorHover
			}
			return core.Style{
				Width:          core.Pt(kit.Pt(cx, 36)),
				Height:         core.Pt(kit.Pt(cx, 36)),
				CornerRadius:   kit.Pt(cx, 8),
				Background:     bg,
				FlexShrink:     core.NoShrink,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
			}
		},
		Children: []core.Node{
			preview.View(mediaview.Spec{
				Fit:    core.Contain,
				Style:  core.Style{Width: core.Pt(kit.Pt(cx, 36)), Height: core.Pt(kit.Pt(cx, 36))},
				Failed: mediaview.FailedIcon(kit.Pt(cx, 18)),
				Placeholder: func(*core.Scope) core.Node {
					return core.Icon{
						SVG:   lucide.Sticker(),
						Style: core.Style{FontSize: kit.Pt(cx, 18), Color: theme.ColorTextMuted},
					}
				},
			}),
		},
	}
}

func filterDiscoveredPacks(packs []mxmodel.DiscoverableImagePack, query string) []mxmodel.DiscoverableImagePack {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return packs
	}
	var matches []mxmodel.DiscoverableImagePack
	for _, pack := range packs {
		if strings.Contains(strings.ToLower(pack.Name), query) || strings.Contains(strings.ToLower(pack.RoomName), query) {
			matches = append(matches, pack)
		}
	}
	return matches
}

func (s *settingsState) discoverPacksPage(cx *core.Scope) core.Node {
	a := s.app
	query := s.stickersQuery
	packs := imagePackList(cx, a.imagePackSource, backend.Service.DiscoverImagePacks)
	return core.View{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Gap: kit.Pt(cx, 10)},
		Children: []core.Node{
			kit.SearchField(cx, query, func() string { return locales.ImagePackSearchPacks(cx) },
				func() string { return locales.ImagePackSearchPacks(cx) }, false, nil, func(value string) { query.Set(value) }, core.Edges{}),
			core.Scroll{
				TestID: "settings-scroll-stickers-discover",
				Style:  core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						all := packs()
						if len(all) == 0 {
							return kit.StatusPage(cx, lucide.Sticker, func() string { return locales.ImagePackDiscoveryEmpty(cx) }, func() string { return locales.ImagePackDiscoveryEmptyHint(cx) })
						}
						matches := filterDiscoveredPacks(all, query.Get())
						if len(matches) == 0 {
							return kit.StatusPage(cx, lucide.Search, func() string { return locales.ImagePackNoMatchingPacks(cx) }, nil)
						}
						rows := make([]core.Node, 0, len(matches))
						for _, pack := range matches {
							p := pack.ImagePackSubscription
							busy := func() bool { return s.discoveredPackBusy(p) }
							rows = append(rows, kit.PrefixedActionRow(cx,
								core.Icon{SVG: lucide.Sticker(), Style: core.Style{FontSize: kit.Pt(cx, 24), Color: theme.ColorTextMuted, FlexShrink: core.NoShrink}},
								func() string { return p.Name },
								func() string {
									return locales.DetailsPackRoomItems(cx, p.RoomName, locales.DetailsPackItems(cx, p.Count))
								},
								kit.CompactButtonBusy(cx, func() string {
									if pack.Watched {
										return locales.ImagePackTabSubscribed(cx)
									}
									return locales.DetailsPackLoad(cx)
								}, kit.ButtonRegular, func() bool { return pack.Watched }, busy, func() {
									a.setImagePackSubscription(p, true, nil)
								}),
								func() { s.previewPack.Set(&p) },
							))
						}
						return kit.BoxedList(cx, rows...)
					}),
				},
			},
		},
	}
}

func (a *App) setImagePackSubscription(pack mxmodel.ImagePackSubscription, watched bool, onOK func()) {
	key := imagePackPendingKey{a.matrix, pack.RoomID, pack.StateKey}
	pending := a.imagePackSubscriptionsPending
	if key.service == nil || pending == nil || pending.GetUntracked(key) {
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

func (a *App) subscribedPackRow(cx *core.Scope, pack mxmodel.ImagePackSubscription, onOpen func()) core.Node {
	busy := func() bool { return a.imagePackSubscriptionBusy(pack) }
	hidden := func() bool {
		if a.accountSnapshot == nil {
			return false
		}
		return isStickerPackHidden(a.accountSnapshot.Get().HiddenStickerPacks, pack.RoomID, pack.StateKey)
	}
	thumb := a.imagePackRowThumb(cx, pack)
	unsubscribe := func() { a.setImagePackSubscription(pack, false, nil) }
	visLabel := func() string {
		if hidden() {
			return locales.ImagePackShow(cx)
		}
		return locales.ImagePackHide(cx)
	}
	visButton := core.View{
		LabelFunc: visLabel,
		Tooltip:   kit.Tooltip(visLabel),
		Role:      core.RoleButton,
		Disabled:  busy,
		OnPress:   func(core.PressEvent) { a.setStickerPackHidden(pack.RoomID, pack.StateKey, !hidden()) },
		Style: core.Style{
			Width:          core.Pt(kit.Pt(cx, 32)),
			Height:         core.Pt(kit.Pt(cx, 32)),
			CornerRadius:   kit.Pt(cx, 7),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
			Hover:          &core.Style{Background: theme.ColorHover},
			Active:         &core.Style{Background: theme.ColorActive},
			Disabled:       &core.Style{Opacity: core.Alpha(0.5)},
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG {
					if hidden() {
						return lucide.EyeOff()
					}
					return lucide.Eye()
				},
				StyleFunc: func() core.Style {
					c := theme.ColorTextSecondary
					if hidden() {
						c = theme.ColorTextFaint
					}
					return core.Style{FontSize: kit.Pt(cx, 16), Color: c}
				},
			},
		},
	}
	unsubBtn := kit.CompactButtonBusy(cx, func() string { return locales.DetailsPackUnload(cx) }, kit.ButtonDestructive, nil, busy, unsubscribe)
	subtitle := func() string {
		if !pack.Available {
			return locales.StickerSubscriptionUnavailable(cx, pack.RoomName)
		}
		if pack.Count > 0 {
			return locales.DetailsPackRoomItems(cx, pack.RoomName, locales.DetailsPackItems(cx, pack.Count))
		}
		return pack.RoomName
	}
	var onPress func()
	if pack.Available && onOpen != nil {
		onPress = func() {
			if !busy() {
				onOpen()
			}
		}
	}
	return kit.PrefixedActionRow(
		cx,
		thumb,
		func() string { return pack.Name },
		subtitle,
		core.View{
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), FlexShrink: core.NoShrink},
			Children: []core.Node{visButton, unsubBtn},
		},
		onPress,
	)
}

type imagePackPreview struct {
	key     imagePackPendingKey
	items   []state.CustomEmoji
	watched bool
}

func (a *App) imagePackPreview(cx *core.Scope, current func() imagePackPreviewTarget, checkWatched bool) func() imagePackPreview {
	type source struct {
		key      imagePackPendingKey
		revision uint64
	}
	key := core.NewMemo(cx, func() source {
		packs, target := a.imagePackSource(), current()
		return source{imagePackPendingKey{packs.service, target.roomID, target.stateKey}, packs.revision}
	})
	preview := core.NewResource(cx, func() (source, bool) {
		s := key.Get()
		return s, s.key.service != nil && s.key.roomID != ""
	}, func(ctx context.Context, s source, _ core.ResourceInfo) (imagePackPreview, error) {
		k := s.key
		return imagePackPreview{
			key:     k,
			items:   k.service.GetRoomImagePackItems(ctx, k.roomID, k.stateKey),
			watched: checkWatched && k.service.IsImagePackWatched(ctx, k.roomID, k.stateKey),
		}, nil
	})
	return func() imagePackPreview {
		p, ok := preview.Get()
		if !ok || p.key != key.Get().key {
			return imagePackPreview{}
		}
		return p
	}
}

func (s *settingsState) packPreviewPage(cx *core.Scope) core.Node {
	a := s.app
	current := func() *mxmodel.ImagePackSubscription { return s.previewPack.Get() }
	busy := func() bool {
		p := current()
		return p != nil && s.discoveredPackBusy(*p)
	}
	preview := a.imagePackPreview(cx, func() imagePackPreviewTarget {
		if p := current(); p != nil {
			return imagePackPreviewTarget{roomID: p.RoomID, stateKey: p.StateKey}
		}
		return imagePackPreviewTarget{}
	}, true)
	watched := core.NewMemo(cx, func() bool { return preview().watched })
	hidden := func() bool {
		p := current()
		if p == nil {
			return false
		}
		if a.accountSnapshot == nil {
			return false
		}
		return isStickerPackHidden(a.accountSnapshot.Get().HiddenStickerPacks, p.RoomID, p.StateKey)
	}
	unsubscribe := func() {
		if p := current(); p != nil {
			a.setImagePackSubscription(*p, false, func() {
				if !cx.Disposed() && s.previewPack.GetUntracked() == p {
					s.previewPack.Set(nil)
				}
			})
		}
	}
	return core.View{
		Style: core.Style{
			FlexGrow:  1,
			MinHeight: core.Pt(0),
			MaxWidth:  core.Pt(kit.Pt(cx, 560)),
			Width:     core.Pct(100),
			AlignSelf: core.AlignCenter,
			Padding:   core.Edges{Left: kit.Pt(cx, 20), Top: kit.Pt(cx, 4), Right: kit.Pt(cx, 20), Bottom: kit.Pt(cx, 16)},
			Gap:       kit.Pt(cx, 12),
		},
		Children: []core.Node{
			kit.BoxedList(cx,
				kit.ActionRow(
					cx,
					func() string { return locales.ImagePackSourceRoom(cx) },
					func() string {
						if p := current(); p != nil {
							return p.RoomName
						}
						return ""
					},
					kit.ExternalLinkIcon(cx),
					func() {
						if p := current(); p != nil && p.RoomID != "" {
							a.openDetailsPage(cx, p.RoomID, detailsPageStickers)
						}
					},
				),
				core.View{
					Style: core.Style{
						Direction:      core.Row,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifySpaceBetween,
						Padding:        kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10)),
						Gap:            kit.Pt(cx, 8),
					},
					Children: []core.Node{
						core.View{
							Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)},
							Children: []core.Node{
								core.Show{When: watched.Get, Then: func(cx *core.Scope) core.Node {
									return kit.CompactButton(cx, func() string {
										if hidden() {
											return locales.ImagePackShow(cx)
										}
										return locales.ImagePackHide(cx)
									}, kit.ButtonRegular, func() {
										if p := current(); p != nil {
											a.setStickerPackHidden(p.RoomID, p.StateKey, !hidden())
										}
									})
								}},
								kit.CompactButton(cx, func() string { return locales.ImagePackExportAction(cx) }, kit.ButtonRegular, func() {
									if p := current(); p != nil {
										a.exportRoomImagePack(p.RoomID, mxmodel.RoomEmotePackStatus{StateKey: p.StateKey, Name: p.Name})
									}
								}),
							},
						},
						core.Show{When: watched.Get,
							Then: func(cx *core.Scope) core.Node {
								return kit.CompactButtonBusy(cx, func() string { return locales.DetailsPackUnload(cx) }, kit.ButtonDestructive, nil, busy, unsubscribe)
							},
							Else: func(cx *core.Scope) core.Node {
								return kit.CompactButtonBusy(cx, func() string { return locales.DetailsPackLoad(cx) }, kit.ButtonRegular, func() bool { return preview().key.service == nil }, busy, func() {
									if p := current(); p != nil {
										a.setImagePackSubscription(*p, true, nil)
									}
								})
							},
						},
					},
				},
			),
			a.imagePackItemsView(
				cx,
				"pack-preview-list",
				func() string { return locales.ImagePackEmpty(cx) },
				func() []state.CustomEmoji { return preview().items },
				nil,
			),
		},
	}
}

func (a *App) openImagePackPreviewDialog(initial imagePackPreviewTarget) {
	presentPopup(a, "image-pack-preview", initial, func(cx *core.Scope, current func() imagePackPreviewTarget, _ func()) kit.PopupSpec {
		preview := a.imagePackPreview(cx, current, false)
		return kit.PopupSpec{
			TitleFunc: func() string {
				if t := current(); t.name != "" {
					return t.name
				}
				return locales.PickerPackFallback(cx)
			},
			Width:            kit.Pt(cx, 460),
			Height:           kit.Pt(cx, 540),
			MobileFullScreen: true,
			Body: []core.Node{
				core.View{
					Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 4), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 16)}},
					Children: []core.Node{
						a.imagePackItemsView(
							cx,
							"room-pack-preview-list",
							func() string { return locales.ImagePackEmpty(cx) },
							func() []state.CustomEmoji { return preview().items },
							nil,
						),
					},
				},
			},
		}
	})
}

const (
	packGridPadding core.Points = 10
	packGridGap     core.Points = 8
)

func packGridFor(factor float32, width core.Points) kit.PickerGrid {
	const base core.Points = 96
	metrics := kit.GridMetrics{
		Padding: kit.ScalePt(2*packGridPadding, factor), Gap: kit.ScalePt(packGridGap, factor), Pitch: kit.ScalePt(base+packGridGap, factor),
		MinCols: 3, MaxCols: 6, Fallback: kit.PickerGrid{Cols: 4, Tile: kit.ScalePt(92, factor)},
	}
	return metrics.Fit(width)
}

func (a *App) imagePackItemsView(
	cx *core.Scope,
	testID string,
	emptyText func() string,
	read func() []state.CustomEmoji,
	remove func(state.CustomEmoji, func(error)),
) core.Node {
	query := core.NewSignal(cx, "")
	all := core.NewMemoFunc(cx, read, slices.Equal)
	filtered := core.NewMemoFunc(cx, func() []state.CustomEmoji {
		text := strings.TrimSpace(query.Get())
		items := all.Get()
		if text == "" {
			return items
		}
		code := strings.ToLower(strings.Trim(text, ":"))
		body := strings.ToLower(text)
		var result []state.CustomEmoji
		for _, item := range items {
			if (code != "" && strings.Contains(strings.ToLower(item.Shortcode), code)) || strings.Contains(strings.ToLower(item.Body), body) {
				result = append(result, item)
			}
		}
		return result
	}, slices.Equal)
	openGalleryAt := func(index int) {
		items := filtered.GetUntracked()
		if index < 0 || index >= len(items) || a.lightbox == nil {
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
	deleting := kit.NewKeyedValues[string, bool](cx)
	var removeItem func(state.CustomEmoji)
	if remove != nil {
		removeItem = func(item state.CustomEmoji) {
			code := item.Shortcode
			if code == "" || deleting.GetUntracked(code) {
				return
			}
			deleting.Set(code, true)
			remove(item, func(err error) {
				deleting.Set(code, false)
				if err != nil {
					a.showErrorToast(err, format.MatrixError(locales.For(cx), err))
				}
			})
		}
	}
	var list core.Ref
	return core.View{
		Style: core.Style{
			FlexGrow:  1,
			MinHeight: core.Pt(0),
			Gap:       kit.Pt(cx, 10),
		},
		Children: []core.Node{
			kit.SearchField(cx, query, func() string { return locales.PickerSearchStickers(cx) }, func() string { return locales.PickerSearchStickers(cx) }, false, nil, func(value string) {
				query.Set(value)
				list.ScrollTo(core.Point{}, false)
			}, core.Edges{}),
			core.LayoutBuilder{
				StyleFunc: func() core.Style {
					if len(filtered.Get()) == 0 {
						return core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}
					}
					return core.Style{
						FlexGrow:     1,
						MinHeight:    core.Pt(0),
						Background:   theme.ColorCard,
						CornerRadius: kit.Pt(cx, 12),
						BorderWidth:  1,
						BorderColor:  theme.ColorBorder,
						Overflow:     core.Hidden,
					}
				},
				Build: func(cx *core.Scope, box core.LayoutBox) core.Node {
					grid := core.NewMemo(cx, func() kit.PickerGrid { return packGridFor(kit.Scale(cx), box.Width()) })
					columns := core.NewMemo(cx, func() int { return grid.Get().Cols })
					tileEdge := func() core.Points { return grid.Get().Tile }
					return core.List{
						Ref: &list, TestID: testID, EstimatedSize: kit.Pt(cx, 118), MaxCells: 14,
						Count:          func() int { return len(filtered.Get()) },
						Key:            func(index int) any { return filtered.Get()[index].Shortcode },
						NumColumnsFunc: columns.Get,
						ColumnGap:      kit.Pt(cx, packGridGap),
						Gap:            kit.Pt(cx, packGridGap),
						Style: core.Style{
							FlexGrow:  1,
							MinHeight: core.Pt(0),
							Padding:   kit.EdgesXY(kit.Pt(cx, packGridPadding), kit.Pt(cx, packGridPadding)),
						},
						Empty: kit.StatusPage(cx, lucide.Sticker, func() string {
							if len(all.Get()) == 0 {
								return emptyText()
							}
							return locales.PickerNoMatchingStickers(cx)
						}, nil),
						Row: func(cx *core.Scope, row core.ListRow) core.Node {
							itemAt := func() (state.CustomEmoji, int, bool) {
								items, index := filtered.Get(), row.Index()
								if index < 0 || index >= len(items) {
									return state.CustomEmoji{}, -1, false
								}
								return items[index], index, true
							}
							return a.imagePackGridTile(cx, tileEdge, itemAt, openGalleryAt, removeItem, deleting.Get)
						},
					}
				},
			},
		},
	}
}

func (a *App) imagePackGridTile(
	cx *core.Scope,
	tileEdge func() core.Points,
	itemAt func() (state.CustomEmoji, int, bool),
	openGalleryAt func(int),
	remove func(state.CustomEmoji),
	deleting func(string) bool,
) core.Node {
	picture := a.mediaSource().Track(cx, func() mxmedia.Ref {
		em, _, ok := itemAt()
		if !ok {
			return mxmedia.Ref{}
		}
		return mxmedia.Ref{MXC: em.URL, MIME: em.MIME, Use: mxmedia.Inline, Size: kit.StickerThumbEdge}
	}, nil)
	tipText := func() string {
		em, _, ok := itemAt()
		if !ok {
			return ""
		}
		if em.Body != "" && em.Body != em.Shortcode {
			return em.Body + " (:" + em.Shortcode + ":)"
		}
		return ":" + em.Shortcode + ":"
	}
	tileBody := core.View{
		LabelFunc: tipText,
		Tooltip:   kit.Tooltip(tipText),
		Role:      core.RoleButton,
		OnPress: func(core.PressEvent) {
			if _, idx, ok := itemAt(); ok {
				openGalleryAt(idx)
			}
		},
		StyleFunc: func() core.Style {
			_, _, ok := itemAt()
			edge := tileEdge()
			if !ok {
				return core.Style{Width: core.Pt(edge), Height: core.Pt(edge + kit.Pt(cx, 20)), FlexShrink: core.NoShrink}
			}
			return core.Style{
				Width:          core.Pt(edge),
				Height:         core.Pt(edge + kit.Pt(cx, 20)),
				CornerRadius:   kit.Pt(cx, 10),
				Padding:        core.Edges{Left: kit.Pt(cx, 6), Right: kit.Pt(cx, 6), Top: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 6)},
				Gap:            kit.Pt(cx, 4),
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				FlexShrink:     core.NoShrink,
				Cursor:         core.CursorPointer,
				Hover:          &core.Style{Background: theme.ColorHover},
				Active:         &core.Style{Background: theme.ColorActive},
			}
		},
		Children: []core.Node{
			core.View{
				StyleFunc: func() core.Style {
					st := core.Style{FlexGrow: 1, Width: core.Pct(100), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: kit.Pt(cx, 4)}
					if _, _, ok := itemAt(); !ok {
						st.Display = core.DisplayNone
					}
					return st
				},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							imgSize := max(kit.Pt(cx, core.Points(48)), tileEdge()-kit.Pt(cx, 24))
							return core.Style{
								Width:          core.Pt(imgSize),
								Height:         core.Pt(imgSize),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
							}
						},
						Children: []core.Node{
							picture.View(mediaview.Spec{
								Fit:    core.Contain,
								Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100)},
								Failed: mediaview.FailedIcon(kit.Pt(cx, 22)),
								Placeholder: func(*core.Scope) core.Node {
									return core.Icon{
										SVG:   lucide.Sticker(),
										Style: core.Style{FontSize: kit.Pt(cx, 22), Color: theme.ColorTextMuted},
									}
								},
							}),
						},
					},
					core.Text{
						ContentFunc: func() string {
							em, _, ok := itemAt()
							if !ok || em.Shortcode == "" {
								return ""
							}
							return ":" + em.Shortcode + ":"
						},
						MaxLines: 1,
						Style: core.Style{
							FontSize:  kit.Pt(cx, 11),
							Color:     theme.ColorTextMuted,
							TextAlign: core.TextAlignCenter,
							MaxWidth:  core.Pct(100),
						},
					},
				},
			},
		},
	}

	if remove == nil {
		return tileBody
	}

	hovered := core.NewSignal(cx, false)
	busy := func() bool {
		em, _, ok := itemAt()
		return ok && deleting(em.Shortcode)
	}
	doRemove := func() {
		if em, _, ok := itemAt(); ok {
			remove(em)
		}
	}
	removeLabel := func() string {
		em, _, ok := itemAt()
		if !ok {
			return ""
		}
		return locales.PersonalImageRemove(cx, em.Shortcode)
	}
	tileWithOverlay := core.View{
		OnMouseEnter: func(core.MouseEvent) { hovered.Set(true) },
		OnMouseLeave: func(core.MouseEvent) { hovered.Set(false) },
		StyleFunc: func() core.Style {
			edge := tileEdge()
			return core.Style{
				Position:   core.Relative,
				Width:      core.Pt(edge),
				Height:     core.Pt(edge + kit.Pt(cx, 20)),
				FlexShrink: core.NoShrink,
			}
		},
		Children: []core.Node{
			tileBody,
			core.Show{
				When: func() bool {
					em, _, ok := itemAt()
					return ok && (hovered.Get() || deleting(em.Shortcode))
				},
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						LabelFunc: removeLabel,
						Tooltip:   kit.Tooltip(removeLabel),
						Role:      core.RoleButton,
						Disabled:  busy,
						OnPress:   func(core.PressEvent) { doRemove() },
						Style: core.Style{
							Position:       core.Absolute,
							Top:            core.Pt(kit.Pt(cx, 4)),
							Right:          core.Pt(kit.Pt(cx, 4)),
							Width:          core.Pt(kit.Pt(cx, 24)),
							Height:         core.Pt(kit.Pt(cx, 24)),
							CornerRadius:   kit.Pt(cx, 12),
							Background:     theme.ColorFill,
							AlignItems:     core.AlignCenter,
							JustifyContent: core.JustifyCenter,
							Cursor:         core.CursorPointer,
							Hover:          &core.Style{Background: theme.ColorFillStrong},
							Active:         &core.Style{Background: theme.ColorActive},
						},
						Children: []core.Node{
							core.Show{
								When: busy,
								Then: func(*core.Scope) core.Node {
									return nsui.Spinner{Size: kit.Pt(cx, 12), LineWidth: kit.Pt(cx, 1.8), Tint: func() core.Color { return a.roles().Accent }}
								},
								Else: func(*core.Scope) core.Node {
									return core.Icon{
										SVG:   lucide.Trash(),
										Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary},
									}
								},
							},
						},
					}
				},
			},
		},
	}

	return kit.ContextMenu(cx,
		core.Style{FlexShrink: core.NoShrink},
		nil,
		tileWithOverlay,
		kit.MenuDestructiveItem(cx, lucide.Trash, removeLabel, doRemove),
	)
}
