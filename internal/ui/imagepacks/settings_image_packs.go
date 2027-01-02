// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package imagepacks

import (
	"context"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/mediaview"
)

type Key struct {
	Service  backend.Service
	RoomID   id.RoomID
	StateKey string
}

type Target struct {
	RoomID   id.RoomID
	StateKey string
	Name     string
}

type Source struct {
	Service  backend.Service
	Revision uint64
}

func packList[T comparable](cx *core.Scope, source func() Source, load func(backend.Service, context.Context) []T) func() []T {
	key := core.NewMemo(cx, source)
	type result struct {
		service backend.Service
		items   []T
	}
	list := core.NewResource(cx, func() (Source, bool) {
		k := key.Get()
		return k, k.Service != nil
	}, func(ctx context.Context, k Source, _ core.ResourceInfo) (result, error) {
		return result{k.Service, load(k.Service, ctx)}, nil
	})
	return core.NewMemoFunc(cx, func() []T {
		r, ok := list.Get()
		if !ok || r.service != key.Get().Service {
			return nil
		}
		return r.items
	}, slices.Equal).Get
}

// Host is what the image packs need from the window.
type Host struct {
	Media mediaview.Source
	// Discovery and Personal subscribe the caller to changes of the packs on
	// offer and of the user's own.
	Discovery func() Source
	Personal  func() Source

	// Busy reports whether pack is being subscribed to or left.
	Busy func(pack mxmodel.ImagePackSubscription) bool
	// Subscribe calls onOK, which may be nil, once the account follows pack or,
	// unless watched, no longer does.
	Subscribe func(pack mxmodel.ImagePackSubscription, watched bool, onOK func())
	// Hidden packs are left out of the picker.
	Hidden    func(roomID id.RoomID, stateKey string) bool
	SetHidden func(roomID id.RoomID, stateKey string, hidden bool)

	AddPersonal    func()
	RemovePersonal func(cx *core.Scope, shortcode string, done func(error))
	Export         func(roomID id.RoomID, pack mxmodel.RoomEmotePackStatus)
	OpenRoomPacks  func(cx *core.Scope, roomID id.RoomID)
	ShowGallery    func(items []state.CustomEmoji, index int)
	ShowError      func(cx *core.Scope, err error)
}

// Page is what the page keeps while the settings are open.
type Page struct {
	Tab   *core.Signal[string]
	Query *core.Signal[string]
	// Preview is the pack being looked at, or nil.
	Preview *core.Signal[*mxmodel.ImagePackSubscription]
}

func (host Host) View(cx *core.Scope, page Page) core.Node {
	tab := page.Tab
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
					subs := packList(cx, host.Discovery, backend.Service.ImagePackSubscriptions)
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
									rows = append(rows, host.SubscribedPackRow(cx, pack, func() {
										cp := pack
										page.Preview.Set(&cp)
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
				Then: func(cx *core.Scope) core.Node { return host.discoverPacksPage(cx, page) },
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
									host.AddPersonal,
								),
							),
							host.Items(
								cx,
								"personal-sticker-list",
								func() string { return locales.ImagePackPersonalEmpty(cx) },
								packList(cx, host.Personal, backend.Service.PersonalImages),
								func(item state.CustomEmoji, done func(error)) {
									host.RemovePersonal(cx, item.Shortcode, done)
								},
							),
						},
					}
				},
			},
		},
	}
}

func (host Host) imagePackRowThumb(cx *core.Scope, pack mxmodel.ImagePackSubscription) core.Node {
	preview := host.Media.Track(cx, func() mxmedia.Ref {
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

func (host Host) discoverPacksPage(cx *core.Scope, page Page) core.Node {
	query := page.Query
	packs := packList(cx, host.Discovery, backend.Service.DiscoverImagePacks)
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
							busy := func() bool { return host.Busy(p) }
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
									host.Subscribe(p, true, nil)
								}),
								func() { page.Preview.Set(&p) },
							))
						}
						return kit.BoxedList(cx, rows...)
					}),
				},
			},
		},
	}
}

func (host Host) SubscribedPackRow(cx *core.Scope, pack mxmodel.ImagePackSubscription, onOpen func()) core.Node {
	busy := func() bool { return host.Busy(pack) }
	hidden := func() bool { return host.Hidden(pack.RoomID, pack.StateKey) }
	thumb := host.imagePackRowThumb(cx, pack)
	unsubscribe := func() { host.Subscribe(pack, false, nil) }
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
		OnPress:   func(core.PressEvent) { host.SetHidden(pack.RoomID, pack.StateKey, !hidden()) },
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

type Preview struct {
	key     Key
	items   []state.CustomEmoji
	watched bool
}

func (host Host) imagePackPreview(cx *core.Scope, current func() Target, checkWatched bool) func() Preview {
	type source struct {
		key      Key
		revision uint64
	}
	key := core.NewMemo(cx, func() source {
		packs, target := host.Discovery(), current()
		return source{Key{packs.Service, target.RoomID, target.StateKey}, packs.Revision}
	})
	preview := core.NewResource(cx, func() (source, bool) {
		s := key.Get()
		return s, s.key.Service != nil && s.key.RoomID != ""
	}, func(ctx context.Context, s source, _ core.ResourceInfo) (Preview, error) {
		k := s.key
		return Preview{
			key:     k,
			items:   k.Service.GetRoomImagePackItems(ctx, k.RoomID, k.StateKey),
			watched: checkWatched && k.Service.IsImagePackWatched(ctx, k.RoomID, k.StateKey),
		}, nil
	})
	return func() Preview {
		p, ok := preview.Get()
		if !ok || p.key != key.Get().key {
			return Preview{}
		}
		return p
	}
}

func (host Host) PreviewPage(cx *core.Scope, selected *core.Signal[*mxmodel.ImagePackSubscription]) core.Node {
	current := func() *mxmodel.ImagePackSubscription { return selected.Get() }
	busy := func() bool {
		p := current()
		return p != nil && host.Busy(*p)
	}
	preview := host.imagePackPreview(cx, func() Target {
		if p := current(); p != nil {
			return Target{RoomID: p.RoomID, StateKey: p.StateKey}
		}
		return Target{}
	}, true)
	watched := core.NewMemo(cx, func() bool { return preview().watched })
	hidden := func() bool {
		p := current()
		return p != nil && host.Hidden(p.RoomID, p.StateKey)
	}
	unsubscribe := func() {
		if p := current(); p != nil {
			host.Subscribe(*p, false, func() {
				if !cx.Disposed() && selected.GetUntracked() == p {
					selected.Set(nil)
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
							host.OpenRoomPacks(cx, p.RoomID)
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
											host.SetHidden(p.RoomID, p.StateKey, !hidden())
										}
									})
								}},
								kit.CompactButton(cx, func() string { return locales.ImagePackExportAction(cx) }, kit.ButtonRegular, func() {
									if p := current(); p != nil {
										host.Export(p.RoomID, mxmodel.RoomEmotePackStatus{StateKey: p.StateKey, Name: p.Name})
									}
								}),
							},
						},
						core.Show{When: watched.Get,
							Then: func(cx *core.Scope) core.Node {
								return kit.CompactButtonBusy(cx, func() string { return locales.DetailsPackUnload(cx) }, kit.ButtonDestructive, nil, busy, unsubscribe)
							},
							Else: func(cx *core.Scope) core.Node {
								return kit.CompactButtonBusy(cx, func() string { return locales.DetailsPackLoad(cx) }, kit.ButtonRegular, func() bool { return preview().key.Service == nil }, busy, func() {
									if p := current(); p != nil {
										host.Subscribe(*p, true, nil)
									}
								})
							},
						},
					},
				},
			),
			host.Items(
				cx,
				"pack-preview-list",
				func() string { return locales.ImagePackEmpty(cx) },
				func() []state.CustomEmoji { return preview().items },
				nil,
			),
		},
	}
}

func (host Host) PreviewPopup(cx *core.Scope, current func() Target) kit.PopupSpec {
	preview := host.imagePackPreview(cx, current, false)
	return kit.PopupSpec{
		TitleFunc: func() string {
			if t := current(); t.Name != "" {
				return t.Name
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
					host.Items(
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

func (host Host) Items(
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
		if index < 0 || index >= len(items) {
			return
		}
		host.ShowGallery(items, index)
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
					host.ShowError(cx, err)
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
							return host.imagePackGridTile(cx, tileEdge, itemAt, openGalleryAt, removeItem, deleting.Get)
						},
					}
				},
			},
		},
	}
}

func (host Host) imagePackGridTile(
	cx *core.Scope,
	tileEdge func() core.Points,
	itemAt func() (state.CustomEmoji, int, bool),
	openGalleryAt func(int),
	remove func(state.CustomEmoji),
	deleting func(string) bool,
) core.Node {
	picture := host.Media.Track(cx, func() mxmedia.Ref {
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
									return nsui.Spinner{Size: kit.Pt(cx, 12), LineWidth: kit.Pt(cx, 1.8), Tint: func() core.Color { return kit.Roles(cx).Accent }}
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
