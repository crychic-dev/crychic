// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/locales"

	"crychic/internal/theme"
)

type TextInputMenuOptions struct {
	Ref   *core.Ref
	Style core.Style
}

func InputMenuShortcut(cx *core.Scope, shift bool, key string) string {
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

func InputMenuItem(
	cx *core.Scope,
	icon func() *core.SVG,
	textFunc func() string,
	shortcut string,
	disabled func() bool,
	onSelect func(),
) core.Node {
	children := MenuItemChildren(cx, icon, textFunc)
	if shortcut != "" {
		children = append(children, core.Text{
			Content:  shortcut,
			MaxLines: 1,
			Style: core.Style{
				FontSize:   Pt(cx, 12),
				Color:      theme.ColorTextMuted,
				FlexShrink: core.NoShrink,
				Margin:     core.Edges{Left: Pt(cx, 12)},
			},
		})
	}
	return base.MenuItem{
		LabelFunc: textFunc,
		Disabled:  disabled,
		OnSelect:  onSelect,
		StyleFunc: func() core.Style { return MenuItemStyle(cx) },
		Children:  children,
	}
}

func TextInputMenu(cx *core.Scope, opts TextInputMenuOptions, trigger core.Node) core.Node {
	if IsMobilePlatform(cx) {
		return core.View{Style: opts.Style, Children: []core.Node{trigger}}
	}
	ref := opts.Ref
	hasAction := func(act core.EditAction) func() bool {
		return func() bool {
			return ref == nil || ref.EditActions()&act == 0
		}
	}

	items := []core.Node{
		InputMenuItem(cx, lucide.Undo2, func() string { return locales.InputMenuUndo(cx) }, InputMenuShortcut(cx, false, "Z"), hasAction(core.EditUndo), func() { ref.Undo() }),
		InputMenuItem(cx, lucide.Redo2, func() string { return locales.InputMenuRedo(cx) }, InputMenuShortcut(cx, true, "Z"), hasAction(core.EditRedo), func() { ref.Redo() }),
		MenuSeparator(cx),
		InputMenuItem(cx, lucide.Scissors, func() string { return locales.InputMenuCut(cx) }, InputMenuShortcut(cx, false, "X"), hasAction(core.EditCut), func() { ref.Cut() }),
		InputMenuItem(cx, lucide.Copy, func() string { return locales.InputMenuCopy(cx) }, InputMenuShortcut(cx, false, "C"), hasAction(core.EditCopy), func() { ref.Copy() }),
		InputMenuItem(cx, lucide.ClipboardPaste, func() string { return locales.InputMenuPaste(cx) }, InputMenuShortcut(cx, false, "V"), hasAction(core.EditPaste), func() { ref.Paste() }),
		InputMenuItem(cx, lucide.Trash, func() string { return locales.InputMenuDelete(cx) }, "", hasAction(core.EditCut), func() { ref.InsertText("") }),
		MenuSeparator(cx),
		InputMenuItem(cx, lucide.TextCursorInput, func() string { return locales.InputMenuSelectAll(cx) }, InputMenuShortcut(cx, false, "A"), hasAction(core.EditSelectAll), func() { ref.SelectAll() }),
	}

	return ContextMenu(cx, opts.Style, nil, trigger, items...)
}
