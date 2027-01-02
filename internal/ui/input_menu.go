// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

type textInputMenuOptions struct {
	Ref   *core.Ref
	Style core.Style
}

func inputMenuShortcut(cx *core.Scope, shift bool, key string) string {
	if cx.Env().OS() == core.OSMacOS {
		if shift {
			return "⇧⌘" + key
		}
		return "⌘" + key
	}
	if shift {
		return "Ctrl+Shift+" + key
	}
	return "Ctrl+" + key
}

func adwInputMenuItem(
	cx *core.Scope,
	icon func() *core.SVG,
	textFunc func() string,
	shortcut string,
	disabled func() bool,
	onSelect func(),
) core.Node {
	children := adwContextMenuItemChildren(cx, icon, textFunc)
	if shortcut != "" {
		children = append(children, core.Text{
			Content:  shortcut,
			MaxLines: 1,
			Style: core.Style{
				FontSize:   kit.Pt(cx, 12),
				Color:      theme.ColorTextMuted,
				FlexShrink: core.NoShrink,
				Margin:     core.Edges{Left: kit.Pt(cx, 12)},
			},
		})
	}
	return base.MenuItem{
		LabelFunc: textFunc,
		Disabled:  disabled,
		OnSelect:  onSelect,
		StyleFunc: func() core.Style { return adwContextMenuItemStyle(cx) },
		Children:  children,
	}
}

func adwTextInputMenu(cx *core.Scope, opts textInputMenuOptions, trigger core.Node) core.Node {
	if isMobilePlatform(cx) {
		return core.View{Style: opts.Style, Children: []core.Node{trigger}}
	}
	ref := opts.Ref
	hasAction := func(act core.EditAction) func() bool {
		return func() bool {
			return ref == nil || ref.EditActions()&act == 0
		}
	}

	items := []core.Node{
		adwInputMenuItem(cx, lucide.Undo2, func() string { return locales.InputMenuUndo(cx) }, inputMenuShortcut(cx, false, "Z"), hasAction(core.EditUndo), func() { ref.Undo() }),
		adwInputMenuItem(cx, lucide.Redo2, func() string { return locales.InputMenuRedo(cx) }, inputMenuShortcut(cx, true, "Z"), hasAction(core.EditRedo), func() { ref.Redo() }),
		adwContextMenuSeparator(cx),
		adwInputMenuItem(cx, lucide.Scissors, func() string { return locales.InputMenuCut(cx) }, inputMenuShortcut(cx, false, "X"), hasAction(core.EditCut), func() { ref.Cut() }),
		adwInputMenuItem(cx, lucide.Copy, func() string { return locales.InputMenuCopy(cx) }, inputMenuShortcut(cx, false, "C"), hasAction(core.EditCopy), func() { ref.Copy() }),
		adwInputMenuItem(cx, lucide.ClipboardPaste, func() string { return locales.InputMenuPaste(cx) }, inputMenuShortcut(cx, false, "V"), hasAction(core.EditPaste), func() { ref.Paste() }),
		adwInputMenuItem(cx, lucide.Trash, func() string { return locales.InputMenuDelete(cx) }, "", hasAction(core.EditCut), func() { ref.InsertText("") }),
		adwContextMenuSeparator(cx),
		adwInputMenuItem(cx, lucide.TextCursorInput, func() string { return locales.InputMenuSelectAll(cx) }, inputMenuShortcut(cx, false, "A"), hasAction(core.EditSelectAll), func() { ref.SelectAll() }),
	}

	return adwContextMenu(cx, opts.Style, nil, trigger, items...)
}
