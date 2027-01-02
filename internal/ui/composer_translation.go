// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/mxrich"
	"crychic/internal/translation"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func (a *App) sendTranslationTarget(roomID id.RoomID) (effective, explicit, roomSource string) {
	if roomID == "" {
		return "", "", ""
	}
	room := a.roomTranslationPrefs(roomID)
	explicit = room.SendTargetLanguage
	roomSource = room.SourceLanguage
	effective = explicit
	if effective == "" {
		effective = roomSource
	}
	return effective, explicit, roomSource
}

func (a *App) saveRoomSendTargetLanguage(roomID id.RoomID, code string) {
	if roomID == "" {
		return
	}
	cfg := a.roomTranslationPrefs(roomID)
	cfg.SendTargetLanguage = code
	a.saveRoomTranslationPrefs(roomID, cfg)
}

// composerTranslateShown reports whether the composer has a translation button.
func (a *App) composerTranslateShown() bool {
	return a.translationPrefs != nil && a.translationPrefs.Get().Enabled
}

func (a *App) canTranslateComposerDraft(cs *composerState) bool {
	if !a.composerTranslateShown() {
		return false
	}
	draft := cs.draft.Get()
	if draft.IsBlank() {
		return false
	}
	trimmed := strings.TrimSpace(draft.RawText())
	if _, _, isCmd := mxmodel.ParseSlashCommand(trimmed); isCmd && !cs.commandWarning.Get().sendsAsText(trimmed) {
		return false
	}
	return true
}

func (a *App) restoreComposerOriginal(cs *composerState) {
	cs.cancelDraftTranslation()
	orig := cs.translationOriginal.GetUntracked()
	cs.translationOriginal.Set(mxrich.Draft{})
	cs.translationResult.Set(mxrich.Draft{})
	if !orig.IsEmpty() {
		cs.setDraft(orig)
	}
}

func (a *App) translateComposerDraft(cx *core.Scope, cs *composerState, targetOverride string) {
	if a.translationPrefs == nil || !a.translationPrefs.GetUntracked().Enabled {
		return
	}
	rid := a.selectedRoom.GetUntracked()
	if rid == "" || !cs.claim() {
		return
	}
	target := strings.TrimSpace(targetOverride)
	if target == "" {
		target, _, _ = a.sendTranslationTarget(rid)
	}
	if target == "" {
		return
	}
	currentDraft := cs.draft.GetUntracked()
	sourceDraft := currentDraft
	if orig := cs.translationOriginal.GetUntracked(); !orig.IsEmpty() && currentDraft.Equal(cs.translationResult.GetUntracked()) {
		sourceDraft = orig
	}
	if sourceDraft.IsBlank() {
		return
	}
	trimmed := strings.TrimSpace(sourceDraft.RawText())
	if _, _, isCmd := mxmodel.ParseSlashCommand(trimmed); isCmd && !cs.commandWarning.GetUntracked().sendsAsText(trimmed) {
		return
	}
	prepared := sourceDraft.PrepareTranslation()
	if !prepared.HasTranslatableText() {
		return
	}

	if a.translator == nil {
		a.showToast(a.translationError(cx, a.translationInitErr))
		return
	}

	lease := cs.lease
	cs.cancelDraftTranslation()
	cs.translationSeq++
	seq := cs.translationSeq
	cs.translating.Set(true)
	originTarget := a.composerTargetOf(cs)
	draftSnapshot := currentDraft
	ctx, cancel := context.WithCancel(context.Background())
	cs.translationCancel = cancel

	provider := a.defaultTranslationProvider()
	translator := a.translator
	rawSegments := prepared.Segments()
	reqSegments := make([]translation.Segment, len(rawSegments))
	for i, seg := range rawSegments {
		reqSegments[i] = translation.Segment{Text: seg}
	}
	format := translation.TextPlain
	if prepared.IsHTML() {
		format = translation.TextHTML
	}
	request := translation.Request{
		Languages: translation.LanguagePair{Target: translation.Language(target)},
		Format:    format,
		Segments:  reqSegments,
	}

	go func() {
		result, err := translator.TranslateText(ctx, provider, request)
		a.postToRoot(func(root *core.Scope) {
			if ctx.Err() != nil || cs.translationSeq != seq || !cs.current(lease) {
				return
			}
			cs.translationCancel = nil
			cs.translating.Set(false)
			// Never clobber newer user input or a different room/thread draft.
			if a.composerTargetOf(cs) != originTarget || !cs.draft.GetUntracked().Equal(draftSnapshot) {
				return
			}
			if err != nil {
				a.showToast(a.translationError(root, err))
				return
			}
			if validationErr := result.ValidateAgainst(request); validationErr != nil {
				a.showToast(a.translationError(root, validationErr))
				return
			}
			translated := make([]string, len(result.Segments))
			for i, seg := range result.Segments {
				translated[i] = seg.Text
			}
			restored := prepared.Restore(translated)
			cs.translationOriginal.Set(sourceDraft)
			cs.translationResult.Set(restored)
			cs.setDraft(restored)
		})
	}()
}

func (a *App) composerTranslationBanner(cx *core.Scope, cs *composerState) core.Node {
	return core.Show{
		When: func() bool {
			orig := cs.translationOriginal.Get()
			cur := cs.draft.Get()
			return !orig.IsEmpty() && !cur.IsEmpty() && !cur.Equal(orig)
		},
		Then: func(cx *core.Scope) core.Node {
			dismiss := func() string { return locales.TranslationDraftDismiss(cx) }
			return core.View{
				TestID: "composer-translation-banner",
				Style: core.Style{
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifySpaceBetween,
					Gap:            kit.Pt(cx, 8),
					Padding:        kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 6)),
					Background:     theme.ColorSidebar,
					Borders:        core.Edges{Bottom: 1},
					BorderColor:    theme.ColorHairline,
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        kit.Pt(cx, 6),
							FlexGrow:   1,
							MinWidth:   core.Pt(0),
						},
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.Languages(),
								Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextMuted, FlexShrink: core.NoShrink},
							},
							core.Text{
								ContentFunc: func() string {
									orig := strings.ReplaceAll(strings.TrimSpace(cs.translationOriginal.Get().PlainText()), "\n", " ")
									return locales.TranslationDraftOriginal(cx, orig)
								},
								MaxLines:      1,
								EllipsizeMode: core.EllipsizeTail,
								Style: core.Style{
									FlexGrow: 1,
									MinWidth: core.Pt(0),
									FontSize: kit.Pt(cx, 12.5),
									Color:    theme.ColorTextMuted,
								},
							},
						},
					},
					core.View{
						Style: core.Style{
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        kit.Pt(cx, 4),
							FlexShrink: core.NoShrink,
						},
						Children: []core.Node{
							withTestID(
								adwCompactButton(cx, func() string { return locales.TranslationDraftRestore(cx) }, adwButtonFlat, func() {
									a.restoreComposerOriginal(cs)
								}),
								"composer-translate-restore",
							),
							withTestID(a.composerDismissButton(cx, dismiss, dismiss, func() {
								cs.translationOriginal.Set(mxrich.Draft{})
								cs.translationResult.Set(mxrich.Draft{})
							}), "composer-translate-dismiss"),
						},
					},
				},
			}
		},
	}
}

func (a *App) triggerComposerTranslate(cx *core.Scope, cs *composerState, menuOpen *core.Signal[bool]) {
	if a.translationPrefs == nil || !a.translationPrefs.GetUntracked().Enabled {
		return
	}
	if cs.translating.GetUntracked() {
		cs.cancelDraftTranslation()
		return
	}
	if target, _, _ := a.sendTranslationTarget(a.selectedRoom.GetUntracked()); target != "" {
		if a.canTranslateComposerDraft(cs) {
			a.translateComposerDraft(cx, cs, "")
		}
		return
	}
	menuOpen.Set(true)
}

func (a *App) composerTranslateButton(cx *core.Scope, cs *composerState, menuOpen *core.Signal[bool]) core.Node {
	buildMenuItems := func(menuCx *core.Scope) []core.Node {
		rid := func() id.RoomID { return a.selectedRoom.Get() }
		selected := func() string {
			effective, _, _ := a.sendTranslationTarget(rid())
			return effective
		}
		list := make([]core.Node, 0, len(translationLanguageOptions))
		for _, opt := range translationLanguageOptions {
			code := opt.Code
			label := opt.Label
			list = append(list, adwContextMenuRadioItemFunc(cx,
				nil,
				func() string { return label },
				func() bool { return selected() == code },
				func() {
					a.saveRoomSendTargetLanguage(rid(), code)
					a.translateComposerDraft(menuCx, cs, code)
				},
			))
		}
		return []core.Node{
			adwContextMenuHeading(cx, func() string { return locales.TranslationDraftTarget(menuCx) }),
			core.Show{
				When: func() bool {
					_, _, src := a.sendTranslationTarget(rid())
					return src != ""
				},
				Then: func(followCx *core.Scope) core.Node {
					return core.Group{
						adwContextMenuRadioItemFunc(cx,
							nil,
							func() string {
								_, _, src := a.sendTranslationTarget(rid())
								return locales.TranslationDraftFollowSource(followCx, translationLanguageLabel(src))
							},
							func() bool {
								_, explicit, _ := a.sendTranslationTarget(rid())
								return explicit == ""
							},
							func() {
								room := rid()
								_, _, src := a.sendTranslationTarget(room)
								a.saveRoomSendTargetLanguage(room, "")
								a.translateComposerDraft(followCx, cs, src)
							},
						),
						adwContextMenuSeparator(cx),
					}
				},
			},
			core.Scroll{
				Style:    core.Style{MaxHeight: core.Pt(kit.Pt(menuCx, 240))},
				Children: list,
			},
		}
	}

	labelFunc := func() string {
		if cs.translating.Get() {
			return locales.TranslationDraftCancel(cx)
		}
		if target, _, _ := a.sendTranslationTarget(a.selectedRoom.Get()); target != "" {
			return locales.TranslationDraftTo(cx, translationLanguageLabel(target))
		}
		return locales.TranslationDraftAction(cx)
	}

	return core.Show{
		When: a.composerTranslateShown,
		Then: func(btnCx *core.Scope) core.Node {
			menu := adwDropdownMenu(cx,
				core.Style{FlexShrink: core.NoShrink},
				core.AlignEnd,
				labelFunc,
				"composer-translate-button",
				core.Show{
					When: cs.translating.Get,
					Then: func(*core.Scope) core.Node {
						return nsui.Spinner{Size: kit.Pt(btnCx, 15), LineWidth: kit.Pt(btnCx, 1.75), Tint: func() core.Color { return a.roles().Text }}
					},
					Else: func(*core.Scope) core.Node {
						return core.Icon{
							SVG: lucide.Languages(),
							StyleFunc: func() core.Style {
								p := a.roles()
								c := p.TextFaint
								if menuOpen.Get() {
									c = p.Text
								} else if a.canTranslateComposerDraft(cs) {
									c = p.TextSecondary
								}
								return core.Style{FontSize: kit.Pt(btnCx, 16), Color: c}
							},
						}
					},
				},
				buildMenuItems(btnCx)...,
			)
			menu.Placement = core.PlaceTop
			menu.Open = menuOpen.Get
			menu.Tooltip = kit.Tooltip(labelFunc)
			menu.OnOpenChange = func(next bool, reason base.Reason) {
				if reason == base.ReasonTriggerPress && next {
					a.triggerComposerTranslate(btnCx, cs, menuOpen)
					return
				}
				menuOpen.Set(next)
			}
			menu.StyleFunc = func() core.Style {
				p := a.roles()
				bg := core.Transparent
				if menuOpen.Get() || cs.translating.Get() {
					bg = p.Active
				}
				st := composerRoundButton(btnCx)
				st.Background = bg
				st.Cursor = core.CursorPointer
				st.Hover = &core.Style{Background: p.Hover}
				return st
			}
			return adwContextMenu(cx,
				core.Style{FlexShrink: core.NoShrink},
				nil,
				menu,
				buildMenuItems(btnCx)...,
			)
		},
	}
}
