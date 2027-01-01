// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/translation"
)

type selectedTextTranslation struct {
	Bounds  core.Bounds
	Result  string
	Loading bool
	Version uint64
	Cancel  context.CancelFunc
}

func dismissSelectedTextTranslation(signal *core.Signal[*selectedTextTranslation]) {
	if cur := signal.GetUntracked(); cur != nil && cur.Cancel != nil {
		cur.Cancel()
	}
	signal.Set(nil)
}

func (a *App) translateSelectedText(rowCx *core.Scope, message *state.Message, text string, bounds core.Bounds, signal *core.Signal[*selectedTextTranslation]) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if a.translationPrefs == nil || !a.translationPrefs.GetUntracked().Enabled {
		return
	}
	request := translation.Request{
		Languages: a.translationLanguages(rowCx, message),
		Format:    translation.TextPlain,
		Segments:  []translation.Segment{{Text: text}},
	}
	if a.translator == nil {
		a.postToRoot(func(root *core.Scope) {
			a.showToast(a.translationError(root, a.translationInitErr))
		})
		return
	}
	dismissSelectedTextTranslation(signal)
	a.translationSequence++
	version := a.translationSequence
	ctx, cancel := context.WithCancel(context.Background())
	signal.Set(&selectedTextTranslation{Bounds: bounds, Loading: true, Version: version, Cancel: cancel})
	provider := a.defaultTranslationProvider()
	translator := a.translator
	go func() {
		result, err := translator.TranslateText(ctx, provider, request)
		rowCx.Post(func() {
			cur := signal.GetUntracked()
			if cur == nil || cur.Version != version {
				return
			}
			cancel()
			if err != nil {
				signal.Set(nil)
				a.showToast(a.translationError(rowCx, err))
				return
			}
			if validationErr := result.ValidateAgainst(request); validationErr != nil {
				signal.Set(nil)
				a.showToast(a.translationError(rowCx, validationErr))
				return
			}
			signal.Set(&selectedTextTranslation{Bounds: bounds, Result: result.Segments[0].Text, Version: version})
		})
	}()
}

func (a *App) messageTranslationAction(target messageMenuTarget) messageMenuAction {
	msgAt := target.Message
	selectedText := func() string {
		if target.SelectedText == nil {
			return ""
		}
		return strings.TrimSpace(target.SelectedText())
	}
	isVisible := func(menuCx *core.Scope) bool {
		if !a.translationPrefs.Get().Enabled {
			return false
		}
		message := msgAt()
		current := a.translationFor(message).Get()
		return !current.Hidden && translationMatches(current, message, a.translationLanguages(menuCx, message))
	}
	return messageMenuAction{
		ID: "translate", Icon: lucide.Languages,
		When: func() bool { return translatableMessage(msgAt()) || selectedText() != "" },
		Label: func(menuCx *core.Scope) string {
			if selectedText() != "" {
				return locales.TranslationTranslateSelected(menuCx)
			}
			if isVisible(menuCx) {
				if a.translationDisplayMode() == config.TranslationDisplayReplace && showMessageBodyText(msgAt()) {
					return locales.TranslationShowOriginal(menuCx)
				}
				return locales.TranslationHide(menuCx)
			}
			return locales.TranslationTranslate(menuCx)
		},
		OnSelect: func(menuCx *core.Scope) {
			if !a.translationPrefs.Get().Enabled {
				a.openSettingsTab("translation")
				return
			}
			if text := selectedText(); text != "" && target.OnTranslateSelected != nil {
				target.OnTranslateSelected(menuCx, text)
				return
			}
			message := msgAt()
			if isVisible(menuCx) {
				a.hideMessageTranslation(message)
				return
			}
			signal := a.translationFor(message)
			current := signal.GetUntracked()
			if current.Hidden && current.Text != "" && translationMatches(current, message, a.translationLanguages(menuCx, message)) {
				current.Hidden = false
				signal.Set(current)
				return
			}
			a.translateMessage(menuCx, message, false)
		},
	}
}
