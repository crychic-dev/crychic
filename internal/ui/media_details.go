// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"
	"mime"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/lightbox"
)

// mediaSizeBadgeMinHeight is the shortest inline media box that still has
// room for the size badge below its centered placeholder.
const mediaSizeBadgeMinHeight = 96

// mediaDetails is what the viewer's details popover lists about a picture
// or video.
type mediaDetails struct {
	Name   string
	Size   int64
	Width  int
	Height int
	Format string
}

func (d mediaDetails) empty() bool {
	return d.Size <= 0 && (d.Width <= 0 || d.Height <= 0) && d.Format == ""
}

func lightboxMediaDetails(t *lightbox.Target) mediaDetails {
	return resolveLightboxMedia(t).details()
}

func (m lightboxMedia) details() mediaDetails {
	t := m.target
	if t == nil {
		return mediaDetails{}
	}
	d := mediaDetails{
		Name:   strings.TrimSpace(t.Filename),
		Size:   t.Size,
		Width:  t.Width,
		Height: t.Height,
		Format: mediaFormatName(t.MIME, t.Filename),
	}
	if m.source == lightboxData {
		d.Size = int64(len(t.Data))
	}
	return d
}

// mediaFormatName names a file's format the way people know it, such as
// JPEG or MP4, from its MIME type, else from its file name's extension.
func mediaFormatName(mimeType, filename string) string {
	if mt, _, err := mime.ParseMediaType(mimeType); err == nil {
		if _, sub, ok := strings.Cut(mt, "/"); ok && sub != "" {
			sub = strings.TrimPrefix(sub, "x-")
			sub = strings.TrimPrefix(sub, "vnd.")
			sub, _, _ = strings.Cut(sub, "+")
			switch sub {
			case "quicktime":
				return "MOV"
			case "matroska":
				return "MKV"
			case "msvideo":
				return "AVI"
			case "icon", "microsoft.icon":
				return "ICO"
			case "octet-stream":
				sub = ""
			}
			if sub != "" {
				return strings.ToUpper(sub)
			}
		}
	}
	if ext := strings.TrimPrefix(filepath.Ext(strings.TrimSpace(filename)), "."); ext != "" && len(ext) <= 5 {
		up := strings.ToUpper(ext)
		if up == "JPG" {
			return "JPEG"
		}
		return up
	}
	return ""
}

// formatPixelDimensions writes a picture's size in pixels, width first.
func formatPixelDimensions(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	return fmt.Sprintf("%d × %d", w, h)
}

// mediaSizeBadge shows a media file's size in the corner of its inline
// box, styled like a video's duration badge.
func (a *App) mediaSizeBadge(size func() int64) core.Node {
	return core.View{
		TestID:        "message-media-size",
		PointerEvents: core.PointerEventsNone,
		Style: core.Style{
			Position:     core.Absolute,
			Right:        core.Pt(a.uiPt(6)),
			Bottom:       core.Pt(a.uiPt(6)),
			Padding:      kit.EdgesXY(a.uiPt(6), a.uiPt(2)),
			CornerRadius: a.uiPt(6),
			Background:   theme.ColorPopover,
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string { return format.ByteSize(size()) },
				MaxLines:    1,
				Style: core.Style{
					FontSize:    a.uiPt(11.5),
					FontWeight:  core.FontWeightMedium,
					FontVariant: core.FontTabularNums,
					Color:       theme.ColorText,
				},
			},
		},
	}
}

// lightboxDetailsButton is the viewer's title bar button that opens a
// popover listing the file's name, size, resolution and format.
func (a *App) lightboxDetailsButton(cx *core.Scope, details func() mediaDetails, video func() bool) core.Node {
	open := core.NewSignal(cx, false)
	title := func() string {
		if video() {
			return locales.ModalVideoDetails(cx)
		}
		return locales.ModalImageDetails(cx)
	}
	trigger := kit.IconButton(cx, lucide.Info, title, open.Get, nil)
	trigger.TestID = "lightbox-details"
	trigger.Role = core.RoleButton
	return base.Popover{
		Open:          open.Get,
		OnOpenChange:  func(v bool, _ base.Reason) { open.Set(v) },
		Placement:     core.PlaceBottom,
		Align:         core.AlignEnd,
		Offset:        kit.Pt(cx, 6),
		Margin:        kit.Pt(cx, 8),
		LabelFunc:     title,
		StartingStyle: kit.PopoverEnterStyle(cx, kit.MotionFromAbove),
		EndingStyle:   kit.PopoverExitStyle(),
		PopupStyleFunc: func() core.Style {
			return core.Style{
				Width:        core.Pt(kit.Pt(cx, 280)),
				MaxWidth:     core.Pct(92),
				CornerRadius: kit.Pt(cx, 12),
				Background:   theme.ColorPopover,
				BorderWidth:  1,
				BorderColor:  theme.ColorBorder,
				Color:        theme.ColorText,
				FontFamily:   kit.OverlayFontFamily(cx),
				Overflow:     core.Hidden,
				Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: theme.ColorShadow}},
				Transition:   kit.TransitionPopover(),
			}
		},
		Trigger: trigger,
		Children: []core.Node{
			core.Show{
				When: open.Get,
				Then: func(cx *core.Scope) core.Node { return a.lightboxDetailsContent(cx, details, title) },
			},
		},
	}
}

func (a *App) lightboxDetailsContent(cx *core.Scope, details func() mediaDetails, title func() string) core.Node {
	return core.View{
		TestID: "lightbox-details-popover",
		Style:  core.Style{Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 14)}, Gap: kit.Pt(cx, 10)},
		Children: []core.Node{
			core.View{
				Style: core.Style{Gap: kit.Pt(cx, 2)},
				Children: []core.Node{
					core.Text{
						ContentFunc: title,
						MaxLines:    1,
						Style:       core.Style{FontSize: kit.Pt(cx, 14.5), FontWeight: core.FontWeightBold, Color: theme.ColorText},
					},
					lightboxDetailsFilename(details),
				},
			},
			lightboxDetailsRows(cx, details),
		},
	}
}

func (a *App) openLightboxDetailsDialog(details mediaDetails, video bool) {
	type payload struct {
		details mediaDetails
		video   bool
	}
	presentPopup(a, "lightbox-details", payload{details: details, video: video}, func(cx *core.Scope, value func() payload, _ func()) kit.PopupSpec {
		curDetails := func() mediaDetails { return value().details }
		title := func() string {
			if value().video {
				return locales.ModalVideoDetails(cx)
			}
			return locales.ModalImageDetails(cx)
		}
		return kit.PopupSpec{
			TitleFunc: title,
			Width:     kit.Pt(cx, 320),
			Body: []core.Node{
				core.View{
					TestID: "lightbox-details-dialog",
					Style:  core.Style{Padding: core.All(kit.Pt(cx, 16)), Gap: kit.Pt(cx, 10)},
					Children: []core.Node{
						lightboxDetailsFilename(curDetails),
						lightboxDetailsRows(cx, curDetails),
					},
				},
			},
		}
	})
}

func lightboxDetailsFilename(details func() mediaDetails) core.Node {
	return core.Show{
		When: func() bool { return details().Name != "" },
		Then: func(cx *core.Scope) core.Node {
			return core.Text{
				ContentFunc:   func() string { return details().Name },
				MaxLines:      2,
				EllipsizeMode: core.EllipsizeMiddle,
				Selectable:    core.SelectableOn,
				Style:         core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted},
			}
		},
	}
}

func lightboxDetailsRows(cx *core.Scope, details func() mediaDetails) core.Node {
	row := func(label func() string, value func() string) core.Node {
		return core.Show{
			When: func() bool { return value() != "" },
			Then: func(*core.Scope) core.Node {
				return core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, JustifyContent: core.JustifySpaceBetween, Gap: kit.Pt(cx, 12)},
					Children: []core.Node{
						core.Text{
							ContentFunc: label,
							MaxLines:    1,
							Style:       core.Style{FontSize: kit.Pt(cx, 12), FontWeight: core.FontWeightMedium, Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
						},
						core.Text{
							ContentFunc: value,
							MaxLines:    1,
							Selectable:  core.SelectableOn,
							Style:       core.Style{FontSize: kit.Pt(cx, 12.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorText, FontVariant: core.FontTabularNums, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
						},
					},
				}
			},
		}
	}
	return core.View{
		Style: core.Style{Gap: kit.Pt(cx, 6)},
		Children: []core.Node{
			row(func() string { return locales.ModalMediaSize(cx) }, func() string { return format.ByteSize(details().Size) }),
			row(func() string { return locales.ModalMediaResolution(cx) }, func() string {
				d := details()
				return formatPixelDimensions(d.Width, d.Height)
			}),
			row(func() string { return locales.ModalMediaFormat(cx) }, func() string { return details().Format }),
		},
	}
}
