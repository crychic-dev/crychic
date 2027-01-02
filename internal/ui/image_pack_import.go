// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/lightbox"
	"crychic/internal/ui/mediaview"
)

const imagePackImportTimeout = 3 * time.Minute

type imagePackImportRequest struct {
	target   mxmodel.ImagePackImportTarget
	roomName string
	packName string
	file     core.File
}

func (a *App) pickImagePackImport(cx *core.Scope, request imagePackImportRequest) {
	if a.matrix == nil || a.imagePackUploads.GetUntracked()[packUploadKey(request.target)] != nil {
		return
	}
	title := locales.ImagePackImport(cx)
	if request.target.ReplaceKey != nil {
		title = locales.ImagePackReplace(cx)
	}
	cx.PickFiles(core.PickFilesOptions{Title: title, Button: locales.CommonSelect(cx)}, func(files []core.File, err error) {
		if err != nil {
			a.showToast(locales.ImagePackImportFailed(cx, err.Error()))
			return
		}
		if len(files) > 0 {
			request.file = files[0]
			a.openImagePackImportDialog(&request)
		}
	})
}

func prepareImagePackFile(ctx context.Context, service backend.Service, request *imagePackImportRequest) (*mxmodel.ImagePackImport, error) {
	file := request.file
	if file.Path != "" {
		if file.Temporary {
			defer os.Remove(file.Path)
		}
		return service.PrepareImagePackImport(ctx, file.Path, request.target)
	}
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()
	tmp, err := os.CreateTemp("", "crychic-image-pack-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(src, mxmodel.MaxImagePackArchiveBytes+1))
	if err = errors.Join(err, tmp.Close()); err != nil {
		return nil, err
	}
	if n > mxmodel.MaxImagePackArchiveBytes {
		return nil, mxmodel.ErrImagePackTooLarge
	}
	return service.PrepareImagePackImport(ctx, tmp.Name(), request.target)
}

func (a *App) openImagePackImportDialog(initial *imagePackImportRequest) {
	if initial == nil {
		return
	}
	presentPopup(a, "image-pack-import", initial, func(cx *core.Scope, currentReq func() *imagePackImportRequest, dismiss func()) kit.PopupSpec {
		staged := core.NewSignal[*mxmodel.ImagePackImport](cx, nil)
		busy := core.NewSignal(cx, false)
		problem := core.NewSignal(cx, "")
		if service := a.matrix; service == nil {
			problem.Set(format.MatrixError(locales.For(cx), mxerr.ErrClientUnavailable))
		} else {
			busy.Set(true)
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), imagePackActionTimeout)
				defer cancel()
				plan, err := prepareImagePackFile(ctx, service, initial)
				cx.Post(func() {
					if cx.Disposed() {
						return
					}
					busy.Set(false)
					if err != nil {
						problem.Set(a.inlineMatrixError(locales.For(cx), err))
						return
					}
					staged.Set(plan)
				})
			}()
		}

		title := func() string {
			if currentReq().target.ReplaceKey != nil {
				return locales.ImagePackReplace(cx)
			}
			return locales.ImagePackImport(cx)
		}
		confirm := func() {
			plan := staged.Get()
			if plan == nil || busy.Get() {
				return
			}
			if a.startImagePackUpload(currentReq(), plan) {
				dismiss()
			}
		}

		return kit.PopupSpec{
			TitleFunc: title,
			Width:     kit.Pt(cx, 460),
			Height:    kit.Pt(cx, 540),
			Body: []core.Node{
				core.View{
					Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: core.All(kit.Pt(cx, 16)), Gap: kit.Pt(cx, 10)},
					Children: []core.Node{
						core.Dynamic(func(cx *core.Scope) core.Node {
							current, plan := currentReq(), staged.Get()
							if plan != nil {
								return a.imagePackImportPreview(cx, current.roomName, current.packName, plan.Preview)
							}
							if busy.Get() {
								return core.View{
									Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
									Children: []core.Node{
										nsui.Spinner{Size: kit.Pt(cx, 22), LineWidth: kit.Pt(cx, 2.2), Tint: func() core.Color { return a.roles().Accent }},
									},
								}
							}
							return core.View{
								Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(kit.Pt(cx, 16))},
								Children: []core.Node{
									kit.InlineError(cx, problem),
								},
							}
						}),
					},
				},
			},
			Footer: []core.Node{
				kit.CompactButton(cx, func() string { return locales.CommonCancel(cx) }, kit.ButtonRegular, dismiss),
				kit.CompactButtonDisabled(cx, title, kit.ButtonSuggested, func() bool { return busy.Get() || staged.Get() == nil }, confirm),
			},
		}
	})
}

type packPreviewRowKind uint8

const (
	packPreviewHeader packPreviewRowKind = iota
	packPreviewAdded
	packPreviewReplaced
	packPreviewRemoved
)

type packPreviewRow struct {
	key       string
	kind      packPreviewRowKind
	code      string
	count     int
	before    mxmodel.ImagePackPreviewImage
	after     mxmodel.ImagePackPreviewImage
	beforeIdx int
	afterIdx  int
}

func (a *App) imagePackImportPreview(cx *core.Scope, roomName, oldName string, preview mxmodel.ImagePackImportPreview) core.Node {
	name := preview.Name
	if name == "" {
		name = locales.PickerPackFallback(cx)
	}
	if oldName == "" {
		oldName = preview.PreviousName
	}

	var gallery []*lightbox.Target
	addGalleryItem := func(key, caption string, pic mxmodel.ImagePackPreviewImage) int {
		if len(pic.Data) == 0 && pic.MXC == "" {
			return -1
		}
		idx := len(gallery)
		gallery = append(gallery, &lightbox.Target{
			Data:         pic.Data,
			DataKey:      key,
			MXC:          pic.MXC,
			MIME:         pic.MIME,
			Caption:      caption,
			IsSticker:    true,
			ReadOnly:     true,
			GalleryIndex: idx,
			Thumb:        mxmedia.Ref{MXC: pic.MXC, Use: mxmedia.Inline, Size: kit.StickerThumbEdge},
		})
		return idx
	}

	var rows []packPreviewRow
	appendSection := func(kind packPreviewRowKind, keyPrefix string, codes []string) {
		if len(codes) == 0 {
			return
		}
		rows = append(rows, packPreviewRow{key: "hdr:" + keyPrefix, kind: packPreviewHeader, code: keyPrefix, count: len(codes)})
		for _, code := range codes {
			row := packPreviewRow{
				key:       keyPrefix + ":" + code,
				kind:      kind,
				code:      code,
				beforeIdx: -1,
				afterIdx:  -1,
			}
			switch kind {
			case packPreviewAdded:
				row.after = preview.After[code]
				row.afterIdx = addGalleryItem("after:"+code, locales.StickerIncomingPreview(cx, code), row.after)
			case packPreviewReplaced:
				row.before = preview.Before[code]
				row.after = preview.After[code]
				row.beforeIdx = addGalleryItem("before:"+code, locales.StickerOriginalPreview(cx, code), row.before)
				row.afterIdx = addGalleryItem("after:"+code, locales.StickerIncomingPreview(cx, code), row.after)
			case packPreviewRemoved:
				row.before = preview.Before[code]
				row.beforeIdx = addGalleryItem("before:"+code, locales.StickerOriginalPreview(cx, code), row.before)
			}
			rows = append(rows, row)
		}
	}
	appendSection(packPreviewAdded, "added", preview.Added)
	appendSection(packPreviewReplaced, "replaced", preview.Replaced)
	appendSection(packPreviewRemoved, "removed", preview.Removed)
	for _, item := range gallery {
		item.Gallery = gallery
	}

	openGallery := func(idx int) {
		if idx < 0 || idx >= len(gallery) || a.lightbox == nil {
			return
		}
		a.lightbox.Set(gallery[idx])
	}

	summaryRows := []core.Node{
		core.View{
			Style: core.Style{Padding: kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10)), Gap: kit.Pt(cx, 2)},
			Children: []core.Node{
				core.Text{Content: name, Style: core.Style{FontSize: kit.Pt(cx, 14), FontWeight: core.FontWeightBold, Color: theme.ColorText}},
				a.imagePackImportText(func() string { return roomName }, true),
				core.Show{
					When: func() bool { return preview.Replace && oldName != "" },
					Then: func(cx *core.Scope) core.Node {
						return a.imagePackImportText(func() string { return locales.ImagePackReplaces(cx, oldName) }, true)
					},
				},
			},
		},
	}

	children := []core.Node{kit.BoxedList(cx, summaryRows...)}
	if preview.Encrypted {
		children = append(children, core.View{
			Style: core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          kit.Pt(cx, 10),
				Padding:      kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 9)),
				CornerRadius: kit.Pt(cx, 10),
				Background:   theme.ColorHover,
			},
			Children: []core.Node{
				core.Icon{
					SVG:   lucide.Info(),
					Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
				},
				core.View{
					Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
					Children: []core.Node{a.imagePackImportText(func() string { return locales.ImagePackImportPrivacy(cx) }, true)},
				},
			},
		})
	}

	children = append(children, core.List{
		TestID:        "image-pack-import-list",
		EstimatedSize: kit.Pt(cx, 52),
		MaxCells:      20,
		Count:         func() int { return len(rows) },
		Key:           func(i int) any { return rows[i].key },
		RowType:       func(i int) any { return rows[i].kind },
		Style:         core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
		Row: func(cx *core.Scope, listRow core.ListRow) core.Node {
			get := func() packPreviewRow {
				i := listRow.Index()
				if i < 0 || i >= len(rows) {
					return packPreviewRow{}
				}
				return rows[i]
			}
			kind, _ := listRow.Type().(packPreviewRowKind)
			return a.imagePackPreviewListRow(cx, kind, get, openGallery)
		},
	})

	return core.View{
		Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Gap: kit.Pt(cx, 10)},
		Children: children,
	}
}

func (a *App) imagePackPreviewListRow(cx *core.Scope, kind packPreviewRowKind, get func() packPreviewRow, openGallery func(int)) core.Node {
	if kind == packPreviewHeader {
		return core.View{
			Style: core.Style{Padding: core.Edges{Top: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 4), Left: kit.Pt(cx, 2)}},
			Children: []core.Node{
				core.Text{
					ContentFunc: func() string {
						row := get()
						var name string
						switch row.code {
						case "added":
							name = locales.ImagePackAdded(cx)
						case "replaced":
							name = locales.ImagePackReplaced(cx)
						default:
							name = locales.ImagePackRemoved(cx)
						}
						return fmt.Sprintf("%s (%d)", name, row.count)
					},
					Style: core.Style{FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightSemibold, Color: theme.ColorTextMuted},
				},
			},
		}
	}

	var thumbs []core.Node
	switch kind {
	case packPreviewAdded:
		thumbs = append(thumbs, a.imagePackPreviewThumb(
			cx,
			func() string { return locales.StickerIncomingPreview(cx, get().code) },
			func() mxmodel.ImagePackPreviewImage { return get().after },
			func() { openGallery(get().afterIdx) },
		))
	case packPreviewRemoved:
		thumbs = append(thumbs, a.imagePackPreviewThumb(
			cx,
			func() string { return locales.StickerOriginalPreview(cx, get().code) },
			func() mxmodel.ImagePackPreviewImage { return get().before },
			func() { openGallery(get().beforeIdx) },
		))
	case packPreviewReplaced:
		thumbs = append(thumbs,
			a.imagePackPreviewThumb(
				cx,
				func() string { return locales.StickerOriginalPreview(cx, get().code) },
				func() mxmodel.ImagePackPreviewImage { return get().before },
				func() { openGallery(get().beforeIdx) },
			),
			core.Icon{
				SVG:   lucide.ArrowRight(),
				Style: core.Style{FontSize: kit.Pt(cx, 14), Color: theme.ColorTextMuted, FlexShrink: core.NoShrink},
			},
			a.imagePackPreviewThumb(
				cx,
				func() string { return locales.StickerIncomingPreview(cx, get().code) },
				func() mxmodel.ImagePackPreviewImage { return get().after },
				func() { openGallery(get().afterIdx) },
			),
		)
	}
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			MinHeight:  core.Pt(kit.Pt(cx, 52)),
			Padding:    kit.EdgesXY(kit.Pt(cx, 6), kit.Pt(cx, 4)),
			Gap:        kit.Pt(cx, 10),
		},
		Children: append(thumbs,
			core.Text{
				ContentFunc: func() string { return ":" + get().code + ":" },
				MaxLines:    1,
				Style:       core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), Color: theme.ColorText},
			},
		),
	}
}

func (a *App) imagePackPreviewThumb(cx *core.Scope, label func() string, getPic func() mxmodel.ImagePackPreviewImage, onPress func()) core.Node {
	handle := a.mediaSource().Track(cx, func() mxmedia.Ref {
		return mxmedia.Ref{MXC: getPic().MXC, Use: mxmedia.Inline, Size: kit.StickerThumbEdge}
	}, nil)
	svgRes := core.NewResource(cx, func() (*mxmedia.Image, bool) {
		pic := getPic()
		if len(pic.Data) == 0 || pic.MIME != "image/svg+xml" {
			return nil, false
		}
		return &mxmedia.Image{SVG: pic.Data}, true
	}, func(_ context.Context, m *mxmedia.Image, _ core.ResourceInfo) (*mxmedia.Image, error) {
		a.pictures.Vectors.Parse(m)
		return m, nil
	})
	placeholder := func(*core.Scope) core.Node {
		return core.Icon{SVG: lucide.Sticker(), Style: core.Style{FontSize: kit.Pt(cx, 18), Color: theme.ColorTextMuted}}
	}
	return core.View{
		LabelFunc: label,
		Tooltip:   kit.Tooltip(label),
		Role:      core.RoleButton,
		OnPress:   func(core.PressEvent) { onPress() },
		Style: core.Style{
			Width:          core.Pt(kit.Pt(cx, 44)),
			Height:         core.Pt(kit.Pt(cx, 44)),
			CornerRadius:   kit.Pt(cx, 8),
			Background:     theme.ColorHover,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
			Cursor:         core.CursorPointer,
			Hover:          &core.Style{Background: theme.ColorActive},
		},
		Children: []core.Node{
			core.Show{
				When: func() bool {
					pic := getPic()
					return len(pic.Data) > 0 && pic.MIME != "image/svg+xml"
				},
				Then: func(*core.Scope) core.Node {
					return core.Image{
						SourceFunc: func() core.ImageSource { return core.ImageSource{Data: getPic().Data} },
						Still:      true,
						ResizeMode: core.Contain,
						Style:      core.Style{Width: core.Pt(kit.Pt(cx, 40)), Height: core.Pt(kit.Pt(cx, 40))},
					}
				},
				Else: func(cx *core.Scope) core.Node {
					return core.Show{
						When: func() bool {
							pic := getPic()
							return len(pic.Data) > 0 && pic.MIME == "image/svg+xml"
						},
						Then: func(*core.Scope) core.Node {
							return a.mediaSource().View(func() *mxmedia.Image { m, _ := svgRes.Get(); return m }, mediaview.Spec{Fit: core.Contain, Style: core.Style{Width: core.Pt(kit.Pt(cx, 40)), Height: core.Pt(kit.Pt(cx, 40))}, Placeholder: placeholder}, nil)
						},
						Else: func(*core.Scope) core.Node {
							return handle.View(mediaview.Spec{
								Fit:         core.Contain,
								Style:       core.Style{Width: core.Pt(kit.Pt(cx, 40)), Height: core.Pt(kit.Pt(cx, 40))},
								Placeholder: placeholder,
							})
						},
					}
				},
			},
		},
	}
}

func (a *App) imagePackImportText(content func() string, muted bool) core.Node {
	color, size := theme.ColorText, a.uiPt(13.5)
	if muted {
		color, size = theme.ColorTextMuted, a.uiPt(12.5)
	}
	return core.Text{
		ContentFunc: content,
		Style:       core.Style{FontSize: size, LineHeight: a.uiPt(19), Color: color},
	}
}
