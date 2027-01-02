// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"strings"
	"time"

	"crychic/internal/locales"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/mediaview"
)

type personalUsageMode uint8

const (
	personalUsageSticker personalUsageMode = iota
	personalUsageEmoji
	personalUsageBoth
)

func (a *App) openSaveCustomEmojiDialog(initial *saveEmojiTarget) {
	if initial == nil {
		return
	}
	presentActionPopup(a, "save-emoji", initial, func(ctl *actionPopupCtl[*saveEmojiTarget]) actionPopupSpec {
		cx := ctl.Cx
		initMode := personalUsageEmoji
		if initial.IsSticker || initial.SelectableUsage {
			initMode = personalUsageSticker
		}
		shortcode := core.NewSignal(cx, initial.SuggestedShortcode)
		description := core.NewSignal(cx, initial.Body)
		usageMode := core.NewSignal(cx, initMode)

		if initial.LocalCleanup != nil {
			cx.Cleanup(initial.LocalCleanup)
		}

		preview := a.mediaSource().Track(cx, func() mxmedia.Ref {
			t := ctl.Target()
			if t.LocalPath != "" {
				return mxmedia.Ref{}
			}
			return mxmedia.Ref{MXC: t.MXC, Use: mxmedia.Inline, Size: kit.EmoteThumbEdge}
		}, nil)

		localPreview := core.NewResource(
			cx,
			func() (string, bool) {
				t := ctl.Target()
				if t.LocalPath == "" {
					return "", false
				}
				return t.LocalPath, true
			},
			func(_ context.Context, path string, _ core.ResourceInfo) (*mxmedia.Image, error) {
				mi, err := mxmedia.DecodeLocalMedia(path, kit.EmoteThumbEdge)
				if err == nil && mi != nil && mi.SVG != nil {
					a.pictures.Vectors.Parse(mi)
				}
				return mi, err
			},
		)

		// An earlier save error is about the shortcode it was given.
		cx.Effect(func() {
			shortcode.Get()
			cx.Untrack(func() { ctl.ErrText.Set("") })
		})
		// shownError is the save error, else what is wrong with the shortcode
		// typed so far, so the rule shows before Save is pressed.
		shownError := func() string {
			if e := ctl.ErrText.Get(); e != "" {
				return e
			}
			if sc := mxmodel.SanitizeEmojiShortcode(shortcode.Get()); sc != "" && !mxmodel.ValidImagePackShortcode(sc) {
				return locales.ImagePackShortcodeInvalid(cx)
			}
			return ""
		}

		placeholder := func(*core.Scope) core.Node {
			return core.Icon{SVG: lucide.Image(), Style: core.Style{FontSize: kit.Pt(cx, 18), Color: theme.ColorTextSecondary}}
		}
		localPic := a.mediaSource().View(
			func() *mxmedia.Image {
				if mi, ok := localPreview.Get(); ok {
					return mi
				}
				return nil
			},
			mediaview.Spec{Fit: core.Contain, Style: core.Style{Width: core.Pt(kit.Pt(cx, 30)), Height: core.Pt(kit.Pt(cx, 30))}},
			func(cx *core.Scope) core.Node {
				return core.Show{
					When: func() bool { return localPreview.Err() != nil && !localPreview.Loading() },
					Then: mediaview.FailedIcon(kit.Pt(cx, 18)),
					Else: placeholder,
				}
			},
		)
		remotePic := preview.View(mediaview.Spec{
			Fit:         core.Contain,
			Style:       core.Style{Width: core.Pt(kit.Pt(cx, 30)), Height: core.Pt(kit.Pt(cx, 30))},
			Failed:      mediaview.FailedIcon(kit.Pt(cx, 18)),
			Placeholder: placeholder,
		})

		return actionPopupSpec{
			Title:    func() string { return locales.ReactionSavePersonalPack(cx) },
			Width:    kit.Pt(cx, 380),
			Gap:      kit.Pt(cx, 12),
			OwnError: true,
			Timeout:  30 * time.Second,
			Body: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 12)},
					Children: []core.Node{
						core.View{
							Style: core.Style{
								Width: core.Pt(kit.Pt(cx, 40)), Height: core.Pt(kit.Pt(cx, 40)), CornerRadius: kit.Pt(cx, 10),
								Background: theme.ColorFill, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
							},
							Children: []core.Node{
								core.Show{
									When: func() bool { return ctl.Target().LocalPath != "" },
									Then: func(*core.Scope) core.Node { return localPic },
									Else: func(*core.Scope) core.Node { return remotePic },
								},
							},
						},
						core.Text{
							ContentFunc: func() string {
								if ctl.Target().SelectableUsage {
									return locales.ModalSavePersonalDesc(cx)
								}
								return locales.ModalSaveEmojiDesc(cx)
							},
							Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), Color: theme.ColorTextMuted},
						},
					},
				},
				core.Show{
					When: func() bool { return ctl.Target().SelectableUsage },
					Then: func(cx *core.Scope) core.Node {
						return kit.ToggleGroup(cx,
							kit.ToggleOption{
								LabelFunc: func() string { return locales.ModalSaveUsageSticker(cx) },
								Active:    func() bool { return usageMode.Get() == personalUsageSticker },
								OnPress:   func() { usageMode.Set(personalUsageSticker) },
							},
							kit.ToggleOption{
								LabelFunc: func() string { return locales.ModalSaveUsageEmoji(cx) },
								Active:    func() bool { return usageMode.Get() == personalUsageEmoji },
								OnPress:   func() { usageMode.Set(personalUsageEmoji) },
							},
							kit.ToggleOption{
								LabelFunc: func() string { return locales.ModalSaveUsageBoth(cx) },
								Active:    func() bool { return usageMode.Get() == personalUsageBoth },
								OnPress:   func() { usageMode.Set(personalUsageBoth) },
							},
						)
					},
				},
				kit.BoxedList(cx,
					kit.EntryRow(cx, func() string { return locales.ModalShortcodeLabel(cx) }, nil, shortcode, false, ctl.Submit),
					kit.EntryRow(cx, func() string { return locales.ModalDescriptionLabel(cx) }, nil, description, false, ctl.Submit),
				),
				core.View{
					Style: core.Style{MinHeight: core.Pt(kit.Pt(cx, 18))},
					Children: []core.Node{
						core.Show{
							When: func() bool { return shownError() != "" },
							Then: func(*core.Scope) core.Node {
								return core.Text{ContentFunc: shownError, Style: core.Style{Color: theme.ColorDanger, FontSize: kit.Pt(cx, 12.5)}}
							},
						},
					},
				},
			},
			ConfirmLabel: func() string { return locales.ModalSave(cx) },
			ConfirmStyle: kit.ButtonSuggested,
			Prepare: func() (func(context.Context) error, func()) {
				t := ctl.Target()
				if t.MXC == "" && t.LocalPath == "" {
					return nil, nil
				}
				sc := mxmodel.SanitizeEmojiShortcode(shortcode.Get())
				if sc == "" {
					ctl.ErrText.Set(locales.ModalShortcodeEmpty(cx))
					return nil, nil
				}
				if !mxmodel.ValidImagePackShortcode(sc) {
					return nil, nil
				}
				service := a.matrix
				if service == nil {
					ctl.ErrText.Set(locales.ModalNotConnected(cx))
					return nil, nil
				}
				mode := usageMode.Get()
				var usages []string
				switch mode {
				case personalUsageSticker:
					usages = []string{mxmodel.ImagePackUsageSticker}
				case personalUsageBoth:
					usages = []string{mxmodel.ImagePackUsageSticker, mxmodel.ImagePackUsageEmoticon}
				default:
					usages = []string{mxmodel.ImagePackUsageEmoticon}
				}
				mxc, localPath, filename, mimeHint, body := t.MXC, t.LocalPath, t.Filename, t.MIME, strings.TrimSpace(description.Get())
				var info map[string]any
				if localPath == "" && mode != personalUsageEmoji {
					info = make(map[string]any)
					if t.Animated != nil {
						info["is_animated"] = *t.Animated
					}
					if t.MIME != "" {
						info["mimetype"] = t.MIME
					}
					if t.Width > 0 {
						info["w"] = t.Width
					}
					if t.Height > 0 {
						info["h"] = t.Height
					}
					if t.Size > 0 {
						info["size"] = t.Size
					}
				}
				return func(ctx context.Context) error {
						if localPath != "" {
							return service.SavePersonalImageFile(ctx, sc, localPath, filename, mimeHint, usages, body)
						}
						return service.SavePersonalImage(ctx, sc, mxc, usages, info, body)
					}, func() {
						switch mode {
						case personalUsageSticker:
							a.showToast(locales.ModalSavedStickerPack(cx))
						case personalUsageBoth:
							a.showToast(locales.ModalSavedPersonalPack(cx, sc))
						default:
							a.showToast(locales.ModalSavedEmojiPack(cx, sc))
						}
					}
			},
		}
	})
}
