// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/ui/kit"
)

func (cs *composerState) expand() {
	cs.emojiPanel.close()
	cs.expanded.Set(true)
	cs.focusEditor()
}

func (cs *composerState) collapse() { cs.expanded.Set(false) }

func (a *App) chatComposerExpanded() bool { return a.composer != nil && a.composer.expanded.Get() }

func (a *App) collapseChatComposer() {
	if a.composer != nil {
		a.composer.collapse()
	}
}

// Keep the timeline mounted while its composer takes the column.
func (cs *composerState) timelineStyle() core.Style {
	if cs.expanded.Get() {
		return core.Style{Display: core.DisplayNone}
	}
	return core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinHeight: core.Pt(0), Position: core.Relative}
}

func (cs *composerState) fillExpanded(st core.Style) core.Style {
	if cs.expanded.Get() {
		st.FlexGrow, st.FlexShrink, st.FlexBasis, st.MinHeight = 1, core.Shrink(1), core.Pt(0), core.Pt(0)
	}
	return st
}

// Reserve Enter for new lines without changing an explicit Ctrl+Enter binding.
func (a *App) composerSendKey(cs *composerState) config.SendKeyMode {
	mode := a.sendKeyMode()
	if mode == config.SendKeyEnter && cs.expanded.Get() {
		return config.SendKeyShiftEnter
	}
	return mode
}

func (a *App) composerExpandButton(cx *core.Scope, cs *composerState) core.Node {
	btn := a.adwIconButtonFunc(cx, lucide.Maximize2, func() string { return locales.ChatEditorExpand(cx) }, nil, cs.expand)
	btn.NoFocus = true
	btn.TestID = "composer-expand"
	btn.Tooltip = a.tooltipFunc(func() string { return locales.ChatEditorExpandTooltip(cx, inputMenuShortcut(cx, true, "E")) })
	btn.Style.Position = core.Absolute
	btn.Style.Top, btn.Style.Right = core.Pt(kit.Pt(cx, 6)), core.Pt(kit.Pt(cx, 8))
	return btn
}

func (a *App) composerToolbar(cx *core.Scope, cs *composerState, format core.Node) core.Node {
	return core.Show{When: cs.expanded.Get, Then: func(cx *core.Scope) core.Node {
		collapse := a.adwIconButtonFunc(cx, lucide.Minimize2, func() string { return locales.ChatEditorCollapse(cx) }, nil, cs.collapse)
		collapse.NoFocus = true
		collapse.TestID = "composer-collapse"
		collapse.Tooltip = a.tooltipFunc(func() string { return locales.ChatEditorCollapseTooltip(cx) })
		return core.View{
			TestID: "composer-toolbar",
			Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: core.NoShrink, Gap: kit.Pt(cx, composerButtonGap)},
			Children: []core.Node{
				core.Scroll{
					Horizontal:    true,
					HideIndicator: true,
					Style:         core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Height: core.Pt(kit.Pt(cx, composerButtonSize))},
					Children:      []core.Node{format},
				},
				collapse,
			},
		}
	}}
}
