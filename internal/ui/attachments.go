// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/mxhtml"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/lightbox"
	"crychic/internal/ui/mediaview"
)

const mediaGridColumns = 3

type attachTab uint8

const (
	attachTabMedia attachTab = iota
	attachTabFiles
	attachTabLinks
)

// linkAttachment is the index-th web link of parent's text.
type linkAttachment struct {
	parent *state.Message
	index  int
	url    string
}

func (item linkAttachment) key() string {
	return strconv.Itoa(item.index) + ":" + cmp.Or(string(item.parent.EventID), item.parent.TransactionID)
}

func attachmentLinkBody(m *state.Message) string {
	if m == nil || m.IsRedacted || m.DecryptionError != "" || m.UnsupportedType != "" || m.Unrenderable {
		return ""
	}
	switch event.MessageType(m.MsgType) {
	case event.MsgText, event.MsgNotice, event.MsgEmote:
		return cmp.Or(m.FormattedBody, m.Body)
	}
	return ""
}

// messageLinks returns the web links m's text shows, in order and each
// once, read through the same link rewriting its row renders with, so
// Matrix permalinks stay pills and are left out.
func messageLinks(m *state.Message) []string {
	body := attachmentLinkBody(m)
	if !strings.Contains(body, "http") {
		return nil
	}
	var doc textview.Document
	if isFormattedMessage(m) {
		doc = mxhtml.Parse(body)
	} else {
		doc = plainTextLinksDocument(body)
	}
	var urls []string
	mapDocumentInlines(rewriteDocumentLinks(doc), func(inlines []textview.Inline) []textview.Inline {
		return mapInlineTree(inlines, func(in textview.Inline, _ func([]textview.Inline) []textview.Inline) []textview.Inline {
			if c, ok := in.(textview.Custom); ok && c.Name == "link" {
				if u := c.Attributes["url"]; mxmodel.IsWebURL(u) && !slices.Contains(urls, u) {
					urls = append(urls, u)
				}
			}
			return []textview.Inline{in}
		})
	})
	return urls
}

type mediaGridRow struct {
	key     string
	columns int
	items   [mediaGridColumns]attachment
}

type attachmentSource struct {
	roomID id.RoomID
	rev    uint64
	count  int
}

type attachmentIndex struct {
	roomID       id.RoomID
	media, files []attachment
	links        []linkAttachment
}

func (out *attachmentIndex) add(m *state.Message) {
	if len(m.Gallery) > 0 {
		for index, media := range m.Gallery {
			item := attachment{m, index}
			if galleryVisual(media) {
				out.media = append(out.media, item)
			} else {
				out.files = append(out.files, item)
			}
		}
	} else if isViewerMessage(m) {
		out.media = append(out.media, attachment{parent: m})
	} else if isAttachmentMessage(m) {
		out.files = append(out.files, attachment{parent: m})
	}
	for index, u := range messageLinks(m) {
		out.links = append(out.links, linkAttachment{m, index, u})
	}
}

// Copy candidates in bounded batches. Store writers mutate messages in place;
// parsing links and probing media formats must never hold the store lock.
func (src attachmentSource) load(ctx context.Context, store *state.Store) (*attachmentIndex, error) {
	out := &attachmentIndex{roomID: src.roomID}
	const batchSize = 128
	var batch [batchSize]*state.Message
	for end := src.count; end > 0; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		start := max(0, end-batchSize)
		items := batch[:0]
		stale := false
		store.WithRLock(func(st *state.Store) {
			timeline := st.Timelines[src.roomID]
			if st.TimelineRev[src.roomID] != src.rev || len(timeline) != src.count {
				stale = true
				return
			}
			for i := end - 1; i >= start; i-- {
				m := timeline[i]
				if m == nil || m.IsRedacted {
					continue
				}
				if m.MediaMXC == "" && len(m.Gallery) == 0 && !strings.Contains(attachmentLinkBody(m), "http") {
					continue
				}
				msg := cloneMessageSnapshot(m)
				msg.Gallery = slices.Clone(m.Gallery)
				items = append(items, msg)
			}
		})
		if stale {
			return nil, context.Canceled
		}
		for _, m := range items {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			out.add(m)
		}
		end = start
	}
	return out, nil
}

func attachmentList[T comparable](cx *core.Scope, items func() []T, key func(T) string, render func(*core.Scope, func() T) core.Node) core.List {
	return core.List{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: core.All(kit.Pt(cx, 8))},
		Count: func() int { return len(items()) },
		Key:   func(i int) any { return key(items()[i]) },
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			item := core.NewMemo(cx, func() T {
				list, i := items(), row.Index()
				if i < 0 || i >= len(list) {
					var zero T
					return zero
				}
				return list[i]
			})
			return render(cx, item.Get)
		},
	}
}

// attachmentsPaneBody builds the shared Media/Files/Links content used in both the
// right sidebar and the narrow-window popup.
func (a *App) attachmentsPaneBody(cx *core.Scope, tileHeight func() core.Points) []core.Node {
	activeTab := core.NewSignal(cx, attachTabMedia)
	source := core.NewMemo(cx, func() attachmentSource {
		rid := a.selectedRoom.Get()
		return readActiveTimeline(a, func(st *state.Store) attachmentSource {
			return attachmentSource{roomID: rid, rev: st.TimelineRev[rid], count: len(st.Timelines[rid])}
		})
	})
	index := core.NewResource(cx, func() (attachmentSource, bool) {
		src := source.Get()
		return src, src.roomID != ""
	}, func(ctx context.Context, src attachmentSource, _ core.ResourceInfo) (*attachmentIndex, error) {
		return src.load(ctx, a.store)
	})
	// Keep this room's rows mounted during refreshes, never across rooms.
	var empty attachmentIndex
	current := func() *attachmentIndex {
		data, ok := index.Get()
		if !ok || data.roomID != a.selectedRoom.Get() {
			return &empty
		}
		return data
	}
	mediaItems := func() []attachment { return current().media }
	fileItems := func() []attachment { return current().files }
	linkItems := func() []linkAttachment { return current().links }

	tabButton := func(tab attachTab, label func() string, countFn func() int) core.Node {
		return core.View{
			OnPress: func(core.PressEvent) { activeTab.Set(tab) },
			StyleFunc: func() core.Style {
				p := a.roles()
				selected := activeTab.Get() == tab
				bg := core.Transparent
				if selected {
					bg = p.Active
				}
				return core.Style{
					FlexGrow:       1,
					Height:         core.Pt(kit.Pt(cx, 30)),
					CornerRadius:   kit.Pt(cx, 7),
					Background:     bg,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Hover:          &core.Style{Background: p.Hover},
				}
			},
			Children: []core.Node{
				core.Text{
					ContentFunc: func() string {
						l := label()
						if c := countFn(); c > 0 {
							return locales.AttachTabCount(cx, l, strconv.Itoa(c))
						}
						return l
					},
					StyleFunc: func() core.Style {
						p := a.roles()
						c := p.TextMuted
						if activeTab.Get() == tab {
							c = p.Text
						}
						return core.Style{
							FontSize:   kit.Pt(cx, 13),
							FontWeight: core.FontWeightSemibold,
							Color:      c,
						}
					},
				},
			},
		}
	}

	// tabPanel shows tab's scrolling list while it has items and its empty
	// state otherwise.
	tabPanel := func(tab attachTab, countFn func() int, list func(cx *core.Scope) core.Node, emptyIcon func() *core.SVG, emptyTitle, emptyDesc func(*core.Scope) string) core.Node {
		return core.Show{
			When: func() bool { return activeTab.Get() == tab },
			Then: func(cx *core.Scope) core.Node {
				return core.Show{
					When: func() bool { return countFn() > 0 },
					Then: list,
					Else: func(cx *core.Scope) core.Node {
						return core.View{
							Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
							Children: []core.Node{
								core.Show{
									When: func() bool { return current() == &empty && index.Loading() },
									Then: kit.RowSpinner,
									Else: func(cx *core.Scope) core.Node {
										return kit.StatusPage(cx, emptyIcon, func() string { return emptyTitle(cx) }, func() string { return emptyDesc(cx) })
									},
								},
							},
						}
					},
				}
			},
		}
	}

	mediaCount := func() int { return len(mediaItems()) }
	fileCount := func() int { return len(fileItems()) }
	linkCount := func() int { return len(linkItems()) }

	return []core.Node{
		core.View{
			Style: core.Style{
				FlexShrink:  core.NoShrink,
				Direction:   core.Row,
				Gap:         kit.Pt(cx, 4),
				Padding:     core.Edges{Left: kit.Pt(cx, 12), Top: kit.Pt(cx, 10), Right: kit.Pt(cx, 12), Bottom: kit.Pt(cx, 10)},
				Borders:     core.Edges{Bottom: 1},
				BorderColor: theme.ColorHairline,
			},
			Children: []core.Node{
				tabButton(attachTabMedia, func() string { return locales.AttachTabMedia(cx) }, mediaCount),
				tabButton(attachTabFiles, func() string { return locales.AttachTabFiles(cx) }, fileCount),
				tabButton(attachTabLinks, func() string { return locales.AttachTabLinks(cx) }, linkCount),
			},
		},
		tabPanel(attachTabMedia, mediaCount, func(cx *core.Scope) core.Node {
			list := attachmentList(cx, mediaItems, attachment.key, func(cx *core.Scope, item func() attachment) core.Node {
				// The tile grows from a zero flex basis along its row.
				return core.View{
					Style:    core.Style{Direction: core.Row},
					Children: []core.Node{a.attachmentImageTile(cx, item, tileHeight, false, false)},
				}
			})
			list.Style.Padding = core.All(kit.Pt(cx, 12))
			list.NumColumns = mediaGridColumns
			list.Gap, list.ColumnGap = kit.Pt(cx, 6), kit.Pt(cx, 6)
			list.EstimatedSize = core.Untracked(cx, tileHeight)
			return list
		}, lucide.Image, locales.AttachNoMediaTitle, locales.AttachNoMediaDesc),
		tabPanel(attachTabFiles, fileCount, func(*core.Scope) core.Node {
			list := attachmentList(cx, fileItems, attachment.key, func(cx *core.Scope, item func() attachment) core.Node {
				return a.attachmentFileRow(cx, item, false, false)
			})
			list.Gap = kit.Pt(cx, 2)
			list.EstimatedSize = kit.Pt(cx, galleryFileHeight)
			return list
		}, lucide.FileText, locales.AttachNoFilesTitle, locales.AttachNoFilesDesc),
		tabPanel(attachTabLinks, linkCount, func(*core.Scope) core.Node {
			list := attachmentList(cx, linkItems, linkAttachment.key, a.attachmentLinkRow)
			list.TestID = "attachment-links"
			list.Gap = kit.Pt(cx, 8)
			list.EstimatedSize = kit.Pt(cx, linkPreviewThumbSize+20)
			return list
		}, lucide.Link, locales.AttachNoLinksTitle, locales.AttachNoLinksDesc),
	}
}

func (a *App) attachmentImageRow(cx *core.Scope, rowAt func() mediaGridRow, gap core.Points, tileHeight func() core.Points, inMessage, inThread bool) core.Node {
	row := core.View{Style: core.Style{Direction: core.Row, Gap: gap}}
	for column := range rowAt().columns {
		row.Children = append(row.Children, a.attachmentImageTile(cx, func() attachment { return rowAt().items[column] }, tileHeight, inMessage, inThread))
	}
	return row
}

const attachmentTileMaxEdge = 320

// attachmentTileRadius is the corner radius of an attachment tile.
const attachmentTileRadius core.Points = 8

func (a *App) attachmentImageTile(cx *core.Scope, itemAt func() attachment, tileHeight func() core.Points, inMessage, inThread bool) core.Node {
	return a.attachmentPictureTile(cx, itemAt, tileHeight, inMessage, inThread, false)
}

func (a *App) attachmentPictureTile(cx *core.Scope, itemAt func() attachment, tileHeight func() core.Points, inMessage, inThread, displayOnly bool) core.Node {
	msgAt := core.NewMemo(cx, func() *state.Message { return itemAt().message() }).Get
	shown := core.NewMemo(cx, func() bool { return a.mediaShown(msgAt()) || msgAt() != nil && msgAt().MediaSpoiler.Marked }).Get
	style := core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}
	tileStyle := func() core.Style {
		return core.Style{
			Width:          core.Pct(100),
			Height:         core.Pt(tileHeight()),
			Position:       core.Relative,
			CornerRadius:   kit.Pt(cx, attachmentTileRadius),
			Overflow:       core.Hidden,
			Background:     theme.ColorCard,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Hover:          &core.Style{Opacity: core.Alpha(0.88)},
		}
	}
	return core.Show{
		When: shown,
		Else: func(cx *core.Scope) core.Node {
			return core.View{Style: style, Children: []core.Node{core.Show{
				When: func() bool { return msgAt() != nil },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						LabelFunc: func() string { return locales.MediaShowHidden(cx) },
						OnPress:   func(core.PressEvent) { a.revealMedia(msgAt()) },
						StyleFunc: tileStyle,
						Children:  []core.Node{a.hiddenMediaPlaceholder(cx)},
					}
				},
			}}}
		},
		Then: func(cx *core.Scope) core.Node {
			ref := func(size int) mxmedia.Ref {
				if !a.mediaShown(msgAt()) && !a.pictureShown(itemAt()) {
					return mxmedia.Ref{}
				}
				return mxmedia.MessageMediaRef(msgAt(), size)
			}
			// Reuse cached timeline pixels instead of requesting the tile size again.
			picture := a.mediaSource().Track(cx, func() mxmedia.Ref { return ref(attachmentTileMaxEdge) }, func() mxmedia.Ref { return ref(inlineImageMaxEdge) })
			var tileRef core.Ref
			openLightbox := func() {
				if !a.pictureShown(itemAt()) {
					a.revealAttachment(itemAt())
					return
				}
				target := a.galleryTarget(itemAt())
				if a.rightPopup != nil && a.rightPopup.GetUntracked() != "" {
					a.closeMobilePopupInstant(func() { a.rightPopup.Set("") })
				}
				a.lightbox.OpenFrom(cx, target, lightbox.Origin{Ref: &tileRef, Radius: kit.Pt(cx, attachmentTileRadius), Fit: core.Cover})
			}
			tile := a.attachmentPicture(cx, msgAt, picture, openLightbox, nil, itemAt)
			tile.Ref = &tileRef
			tile.StyleFunc = tileStyle
			if displayOnly {
				tile.OnPress = nil
				return core.View{Style: style, Children: []core.Node{tile}}
			}
			parentAt := func() *state.Message { return itemAt().parent }
			if inMessage {
				return a.adwUnifiedMessageContextMenu(cx, style, nil, tile, messageMenuTarget{
					Kind:         messageMenuMedia,
					Message:      parentAt,
					Media:        itemAt,
					InThread:     inThread,
					OpenLightbox: openLightbox,
				})
			}
			return a.adwAttachmentPaneContextMenu(cx, style, nil, tile, messageMenuTarget{
				Kind:            messageMenuAttachmentPane,
				Message:         parentAt,
				Media:           itemAt,
				OpenLightbox:    openLightbox,
				OnJumpToMessage: a.attachmentPaneJump(parentAt),
			})
		},
	}
}

// attachmentPicture keeps reveal, retry and open in the same order on tiles,
// inline pictures and map thumbnails. The caller owns the box and media ref.
func (a *App) attachmentPicture(cx *core.Scope, msgAt func() *state.Message, picture *mediaview.Handle, open func(), mapLabel func() string, tileAt func() attachment) core.View {
	itemAt := tileAt
	if itemAt == nil {
		itemAt = func() attachment { return attachment{parent: msgAt()} }
	}
	shown := func() bool { return a.pictureShown(itemAt()) }
	hidden := func() bool { return a.spoilerHidden(itemAt()) }
	origin := core.NewSignal(cx, core.Point{X: -1, Y: -1})
	fit, spinner, badge := core.Contain, kit.Pt(cx, 20), kit.Pt(cx, 44)
	if tileAt != nil {
		fit, spinner, badge = core.Cover, kit.Pt(cx, 18), kit.Pt(cx, 32)
	}
	placeholder := a.mediaPlaceholder(msgAt)
	failed := mediaview.FailedIcon(kit.Pt(cx, 16))
	if mapLabel != nil {
		failed = mediaview.FailedIcon(kit.Pt(cx, 22))
		placeholder = func(*core.Scope) core.Node {
			return core.Icon{SVG: lucide.MapPin(), Style: core.Style{FontSize: kit.Pt(cx, 22), Color: theme.ColorTextFaint}}
		}
	}
	return core.View{
		LabelFunc: func() string {
			if hidden() {
				return spoilerLabel(cx, msgAt())
			}
			if !shown() {
				return locales.MediaShowHidden(cx)
			}
			if picture.Failed() {
				return locales.CommonRetry(cx)
			}
			if mapLabel != nil {
				return mapLabel()
			}
			m := msgAt()
			switch {
			case m != nil && m.IsSticker:
				return locales.MsgViewStickerLabel(cx)
			case isVideoMessage(m):
				return locales.AttachPlayVideoLabel(cx)
			}
			return locales.AttachViewImageLabel(cx)
		},
		OnPress: func(ev core.PressEvent) {
			m := msgAt()
			if m == nil {
				return
			}
			if !shown() {
				if !ev.Keyboard && ev.Position != (core.Point{}) {
					origin.Set(ev.Position)
				} else {
					origin.Set(core.Point{X: -1})
				}
				a.revealAttachment(itemAt())
				return
			}
			if picture.Failed() {
				picture.Retry()
				return
			}
			open()
		},
		Children: []core.Node{
			core.Show{
				When: shown,
				Then: func(*core.Scope) core.Node {
					return picture.View(mediaview.Spec{
						Fit: fit, Style: kit.FillBox,
						Backdrop: func() bool { m := msgAt(); return mapLabel == nil && m != nil && !m.IsSticker },
						Loading: func(*core.Scope) core.Node {
							return picture.LoadingRing(spinner, kit.Pt(cx, 2), func() core.Color { return a.roles().TextSubtle })
						},
						Failed: failed, Placeholder: placeholder,
					})
				},
				Else: func(*core.Scope) core.Node {
					return core.Show{When: func() bool { return !hidden() }, Then: a.hiddenMediaPlaceholder}
				},
			},
			core.Presence{
				When: func() bool {
					m := msgAt()
					return hidden() || m != nil && m.MediaSpoiler.Marked && picture.Loading() && !picture.Shown()
				},
				Then: func(cx *core.Scope) core.Node {
					return a.spoilerVeil(cx, itemAt, picture.Current, origin)
				},
			},
			core.Show{
				When: func() bool { return shown() && isVideoMessage(msgAt()) },
				Then: func(*core.Scope) core.Node {
					return a.videoBadges(func() time.Duration {
						if m := msgAt(); m != nil {
							return m.MediaDuration
						}
						return 0
					}, badge)
				},
			},
		},
	}
}

// inlineMediaRadius is the corner radius of a picture in the timeline.
const inlineMediaRadius core.Points = 10

func (a *App) timelinePicture(cx *core.Scope, msgAt func() *state.Message, mediaWidth func() core.Points) core.Node {
	shown := func() bool { return a.pictureShown(attachment{parent: msgAt()}) }
	picture := a.mediaSource().Track(cx, func() mxmedia.Ref {
		m := msgAt()
		if m == nil || !a.mediaShown(m) && !shown() {
			return mxmedia.Ref{}
		}
		return mxmedia.MessageMediaRef(m, inlineImageMaxEdge)
	}, nil)

	boxSize := func() (core.Points, core.Points) {
		m := msgAt()
		if m == nil {
			return kit.Pt(cx, core.Points(240)), kit.Pt(cx, core.Points(160))
		}
		return inlineImageBoxSizeScaled(kit.Scale(cx), m.MediaWidth, m.MediaHeight, m.IsSticker, a.chatImageScaleFactor(), mediaWidth())
	}
	// The file size shows until the picture does, so people know
	// what a hidden or still loading picture will cost to fetch.
	showSize := func() bool {
		m := msgAt()
		if m == nil || m.IsSticker || m.MediaSpoiler.Marked || m.MediaSize <= 0 || picture.Shown() {
			return false
		}
		_, h := boxSize()
		return h >= kit.Pt(cx, core.Points(mediaSizeBadgeMinHeight))
	}

	borderWidth := func() core.Points {
		if m := msgAt(); m != nil && m.IsSticker && shown() {
			return 0
		}
		return 1
	}
	var mediaRef core.Ref
	view := a.attachmentPicture(cx, msgAt, picture, func() {
		if m := msgAt(); m != nil {
			inset := borderWidth()
			a.lightbox.OpenFrom(cx, lightboxTargetFromMessage(m), lightbox.Origin{
				Ref: &mediaRef, Inset: inset, Radius: kit.Pt(cx, inlineMediaRadius) - inset, Fit: core.Contain,
			})
		}
	}, nil, nil)
	view.TestID = "message-media"
	view.Ref = &mediaRef
	view.StyleFunc = func() core.Style {
		p := a.roles()
		w, h := boxSize()
		bg := p.Card
		bw := borderWidth()
		if bw == 0 {
			bg = core.Transparent
		}
		return core.Style{
			AlignSelf:      core.AlignStart,
			Width:          core.Pt(w),
			Height:         core.Pt(h),
			Margin:         core.Edges{Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 2)},
			Position:       core.Relative,
			CornerRadius:   kit.Pt(cx, inlineMediaRadius),
			Overflow:       core.Hidden,
			Background:     bg,
			BorderWidth:    bw,
			BorderColor:    p.Border,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		}
	}
	view.Children = append(view.Children, core.Show{
		When: showSize,
		Then: func(*core.Scope) core.Node {
			return a.mediaSizeBadge(func() int64 {
				if m := msgAt(); m != nil {
					return m.MediaSize
				}
				return 0
			})
		},
	})
	return view
}

func (a *App) mediaPlaceholder(msgAt func() *state.Message) func(*core.Scope) core.Node {
	return func(*core.Scope) core.Node {
		if isVideoMessage(msgAt()) {
			// The play button marks a video without a thumbnail.
			return core.Group{}
		}
		return core.Icon{
			SVG:   lucide.Image(),
			Style: core.Style{FontSize: a.uiPt(22), Color: theme.ColorTextFaint},
		}
	}
}

func (a *App) attachmentFileRow(cx *core.Scope, itemAt func() attachment, inMessage, inThread bool) core.Node {
	textScale := func() float32 {
		if inMessage {
			return a.chatTextScaleFactor()
		}
		return 1
	}
	msgAt := core.NewMemo(cx, func() *state.Message { return itemAt().message() }).Get
	trigger := a.spoilerGuard(itemAt, func(cx *core.Scope) core.Node { return a.attachmentFileContent(cx, msgAt, textScale, inMessage, false) })
	parentAt := func() *state.Message { return itemAt().parent }
	if inMessage {
		return a.adwUnifiedMessageContextMenu(cx, core.Style{}, nil, trigger, messageMenuTarget{
			Kind:     messageMenuFile,
			Message:  parentAt,
			Media:    itemAt,
			InThread: inThread,
		})
	}
	return a.adwAttachmentPaneContextMenu(cx, core.Style{}, nil, trigger, messageMenuTarget{
		Kind:            messageMenuAttachmentPane,
		Message:         parentAt,
		Media:           itemAt,
		OnJumpToMessage: a.attachmentPaneJump(parentAt),
	})
}

func (a *App) attachmentFileContent(cx *core.Scope, msgAt func() *state.Message, textScale func() float32, inMessage, standalone bool) core.View {
	dlState := func() (downloadItem, bool) {
		m := msgAt()
		if m == nil {
			return downloadItem{}, false
		}
		return a.downloadForFile(m.MediaMXC, m.MediaFile)
	}
	isDownloading := func() bool {
		dl, ok := dlState()
		return ok && dl.Status == downloadActive
	}
	isSaved := func() bool {
		dl, ok := dlState()
		return ok && dl.Status == downloadDone && dl.Path != ""
	}

	savedLabel := func() string {
		dl, _ := dlState()
		if standalone {
			return locales.DlShowInFolderLower(cx)
		}
		return a.savedDownloadLabel(cx, dl)
	}
	row := core.View{
		LabelFunc: func() string {
			if isSaved() {
				return savedLabel()
			}
			if isDownloading() {
				return locales.AttachDownloadingLabel(cx)
			}
			return locales.AttachDownloadLabel(cx)
		},
		Tooltip: kit.Tooltip(func() string {
			if isSaved() {
				return savedLabel()
			}
			if isDownloading() {
				return locales.AttachDownloading(cx)
			}
			return locales.AttachDownload(cx)
		}),
		OnPress: func(core.PressEvent) {
			a.downloadOrRevealAttachment(cx, msgAt())
		},
		StyleFunc: func() core.Style {
			st := core.Style{
				Direction:  core.Row,
				AlignItems: core.AlignCenter,

				Gap:          kit.Pt(cx, 12),
				Padding:      kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 9)),
				CornerRadius: kit.Pt(cx, 10),
				Background:   core.Transparent,
				Hover:        &core.Style{Background: theme.ColorHover},
			}
			if standalone {
				st.Padding = kit.EdgesXY(kit.Pt(cx, 11), kit.Pt(cx, 9))
				st.Gap = kit.Pt(cx, 10)
				st.CornerRadius = 0
			} else if inMessage {
				st.MinHeight = core.Pt(galleryFileRowHeight(kit.Scale(cx), textScale()))
			}
			return st
		},
		Children: []core.Node{
			core.Icon{
				SVGFunc: func() *core.SVG { return attachmentIcon(msgAt()) },
				Style:   core.Style{FontSize: kit.Pt(cx, 20), FlexShrink: core.NoShrink, Color: theme.ColorTextSecondary},
			},
			// Filename + metadata / live download progress
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { return attachmentTitle(locales.For(cx), msgAt()) },
						MaxLines:    1,
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize:   kit.ScalePt(kit.Pt(cx, 13.5), textScale()),
								FontWeight: core.FontWeightSemibold,
								Color:      theme.ColorText,
							}
						},
					},
					core.Text{
						ContentFunc: func() string {
							if dl, ok := dlState(); ok {
								switch dl.Status {
								case downloadActive:
									if dl.Total > 0 {
										return locales.AttachDownloadingProgress(cx, format.ByteSize(dl.Downloaded), format.ByteSize(dl.Total), fmt.Sprintf("%.0f", dl.progressPct()))
									}
									return locales.AttachDownloading(cx)
								case downloadPaused:
									if dl.Total > 0 {
										return locales.DlPausedProgress(cx, format.ByteSize(dl.Downloaded), format.ByteSize(dl.Total), fmt.Sprintf("%.0f", dl.progressPct()))
									}
									return locales.DlPaused(cx)
								case downloadDone:
									if meta := attachmentMeta(locales.For(cx), msgAt()); meta != "" {
										return locales.AttachSavedWithMeta(cx, meta)
									}
									return locales.AttachSaved(cx)
								}
							}
							return attachmentMeta(locales.For(cx), msgAt())
						},
						MaxLines: 1,
						StyleFunc: func() core.Style {
							p := a.roles()
							c := p.TextMuted
							if isDownloading() {
								c = p.Accent
							}
							return core.Style{FontSize: kit.ScalePt(kit.Pt(cx, 11.5), textScale()), Color: c}
						},
					},
				},
			},
			// Trailing download / live progress ring / show-in-folder icon
			core.View{
				Style: core.Style{
					Width:          core.Pt(kit.Pt(cx, 28)),
					Height:         core.Pt(kit.Pt(cx, 28)),
					FlexShrink:     core.NoShrink,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.Show{
						When: isDownloading,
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
								Size:      kit.Pt(cx, 18),
								LineWidth: kit.Pt(cx, 2.2),
								Tint:      func() core.Color { return a.roles().Accent },
							}
						},
						Else: func(cx *core.Scope) core.Node {
							return core.Show{
								When: isSaved,
								Then: func(cx *core.Scope) core.Node {
									return core.Icon{
										SVGFunc: func() *core.SVG {
											dl, _ := dlState()
											return a.savedDownloadIcon(cx, dl)
										},
										Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorText},
									}
								},
								Else: func(cx *core.Scope) core.Node {
									return core.Icon{
										SVG:   lucide.Download(),
										Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary},
									}
								},
							}
						},
					},
				},
			},
		},
	}
	return core.View{
		Children: []core.Node{
			row,
			core.Show{
				When: func() bool { return isSchemeAttachment(msgAt()) },
				Then: func(cx *core.Scope) core.Node {
					if standalone {
						return core.Group{
							core.View{Style: core.Style{Height: core.Pt(1), Background: theme.ColorHairline}},
							a.schemeImportRow(cx, msgAt, textScale, false),
						}
					}
					return a.schemeImportRow(cx, msgAt, textScale, true)
				},
			},
		},
	}
}

func (a *App) timelineFileCard(cx *core.Scope, msgAt func() *state.Message) core.Node {
	card := a.attachmentFileContent(cx, msgAt, a.chatTextScaleFactor, true, true)
	card.TestID = "message-attachment"
	card.StyleFunc = func() core.Style {
		return core.Style{
			AlignSelf:    core.AlignStart,
			MaxWidth:     core.Pt(kit.Pt(cx, 360)),
			Margin:       core.Edges{Top: kit.Pt(cx, 4), Bottom: kit.Pt(cx, 2)},
			CornerRadius: kit.Pt(cx, 10),
			Overflow:     core.Hidden,
			Background:   theme.ColorCard,
		}
	}
	return card
}

// attachmentPaneJump closes the narrow-window popup and jumps to the
// message an attachment pane row came from.
func (a *App) attachmentPaneJump(parentAt func() *state.Message) func(*core.Scope) {
	return func(*core.Scope) {
		if p := parentAt(); p != nil && p.EventID != "" {
			if a.rightPopup != nil && a.rightPopup.Get() != "" {
				a.rightPopup.Set("")
			}
			a.jumpToMessageFrom(p.RoomID, p.EventID, "")
		}
	}
}

// attachmentLinkRow shows a shared link as a social preview card: bundled or
// homeserver-fetched thumbnail, title, description/site name, destination host,
// and who sent it when. Falls back to the link icon and URL when no preview is
// available.
func (a *App) attachmentLinkRow(cx *core.Scope, itemAt func() linkAttachment) core.Node {
	urlAt := func() string { return itemAt().url }
	parentAt := func() *state.Message { return itemAt().parent }

	previewKey := func() (urlPreviewKey, bool) {
		a.observeURLPreviewPolicy()
		item := itemAt()
		if item.url == "" || item.parent == nil || hidesLinkPreview(item.parent) {
			return urlPreviewKey{}, false
		}
		if lp := linkPreviewOf(item.parent); lp != nil && lp.URL == item.url {
			return urlPreviewKey{}, false
		}
		if p := a.urlPreviewService(); p == nil || !p.URLPreviewsAllowed(item.parent.RoomID) {
			return urlPreviewKey{}, false
		}
		return urlPreviewKey{room: item.parent.RoomID, url: item.url}, true
	}

	fetched := a.trackURLPreview(cx, previewKey)

	previewAt := func() *state.LinkPreview {
		item := itemAt()
		if item.parent == nil {
			return nil
		}
		if lp := linkPreviewOf(item.parent); lp != nil && lp.URL == item.url {
			return lp
		}
		k, ok := previewKey()
		if !ok {
			return nil
		}
		if p, ok := fetched.Get(); ok {
			if p != nil && p.URL == k.url {
				return p
			}
			return nil
		}
		return a.urlPreviewService().PeekURLPreview(k.url)
	}

	title := func() string {
		if t := linkPreviewTitle(previewAt()); t != "" {
			return t
		}
		return linkDestination(urlAt())
	}
	detail := func() string {
		if p := previewAt(); p != nil {
			if p.Title != "" && p.Description != "" {
				return p.Description
			}
			if p.SiteName != "" {
				return p.SiteName
			}
		}
		return urlAt()
	}
	meta := func() string {
		m := parentAt()
		if m == nil {
			return ""
		}
		sent := formatSidebarTimestamp(locales.For(cx), m.Timestamp)
		if p := previewAt(); p != nil {
			if host := linkPreviewHost(p); host != "" {
				return locales.AttachLinkSource(cx, host, m.SenderName, sent)
			}
		}
		return locales.AttachLinkMeta(cx, m.SenderName, sent)
	}
	imageRef := func() mxmedia.Ref {
		p := previewAt()
		if p == nil || p.ImageMXC == "" || !a.mediaShown(parentAt()) {
			return mxmedia.Ref{}
		}
		return mxmedia.Ref{MXC: p.ImageMXC, File: p.ImageFile, MIME: p.ImageMime, Use: mxmedia.Inline, Size: int(kit.Pt(cx, linkPreviewThumbSize)) * 2}
	}
	fallbackIcon := func(*core.Scope) core.Node {
		return core.Icon{
			SVG:   lucide.Link(),
			Style: core.Style{FontSize: kit.Pt(cx, 18), Color: theme.ColorTextSecondary},
		}
	}

	row := core.View{
		TestID:    "attachment-link-card",
		LabelFunc: func() string { return formatLinkMenuOpenLabel(locales.For(cx), urlAt()) },
		Tooltip:   kit.Tooltip(func() string { return formatLinkHoverTooltip(locales.For(cx), urlAt()) }),
		OnPress:   func(core.PressEvent) { cx.OpenURL(urlAt(), nil) },
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          kit.Pt(cx, 10),
			Padding:      kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 9)),
			CornerRadius: kit.Pt(cx, 10),
			Overflow:     core.Hidden,
			Cursor:       core.CursorPointer,
			Background:   theme.ColorCard,
			Hover:        &core.Style{Background: theme.ColorHover},
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:          core.Pt(kit.Pt(cx, linkPreviewThumbSize)),
					Height:         core.Pt(kit.Pt(cx, linkPreviewThumbSize)),
					FlexShrink:     core.NoShrink,
					CornerRadius:   kit.Pt(cx, 8),
					Overflow:       core.Hidden,
					Background:     theme.ColorHover,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{
					core.Show{
						When: func() bool { return imageRef().MXC != "" },
						Then: func(cx *core.Scope) core.Node {
							picture := a.mediaSource().Track(cx, imageRef, nil)
							return picture.View(mediaview.Spec{
								Fit:         core.Cover,
								Style:       kit.FillBox,
								Failed:      mediaview.FailedIcon(kit.Pt(cx, 18)),
								Placeholder: fallbackIcon,
							})
						},
						Else: fallbackIcon,
					},
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
				Children: []core.Node{
					core.Text{
						ContentFunc: title,
						MaxLines:    1,
						Style:       core.Style{FontSize: kit.Pt(cx, 13.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
					},
					core.Text{
						ContentFunc: detail,
						MaxLines:    1,
						Style:       core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSecondary},
					},
					core.Text{
						ContentFunc: meta,
						MaxLines:    1,
						Style:       core.Style{FontSize: kit.Pt(cx, 11.5), Color: theme.ColorTextMuted},
					},
				},
			},
		},
	}
	return a.adwAttachmentPaneContextMenu(cx, core.Style{}, nil, row, messageMenuTarget{
		Kind:            messageMenuAttachmentPane,
		Message:         parentAt,
		HoveredLink:     urlAt,
		OnJumpToMessage: a.attachmentPaneJump(parentAt),
	})
}
