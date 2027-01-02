// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/schemes"
)

func coreAppearance(mode config.AppearanceMode) core.Appearance {
	switch mode {
	case config.AppearanceLight:
		return core.AppearanceLight
	case config.AppearanceDark:
		return core.AppearanceDark
	default:
		return core.AppearanceSystem
	}
}

func (a *App) initThemeSignals(cx *core.Scope) {
	a.schemes = core.NewSignalFunc(cx, schemes.Load(a.dirs.Config), nil)
	a.env = a.bindUIEnv(cx, &a.verticalBar)
}

// look is what besides the scheme decides the app's colors: the user's
// contrast and accent, and the system's request for more contrast.
func (a *App) look(cx *core.Scope) theme.Look {
	var l theme.Look
	if a.contrast != nil {
		l.Contrast, l.Accent = a.contrast.Get(), a.accentColor.Get()
	}
	if cx != nil {
		l.HighContrast = cx.Env().IncreaseContrast()
		if l.Accent == config.AccentSystem {
			l.SystemAccent = cx.Env().AccentColor()
		}
	}
	return l
}

// activeSchemes returns the loaded color schemes with Android's live Material
// You dynamic scheme prepended when running on Android 12+.
func (a *App) activeSchemes(cx *core.Scope) theme.Registry {
	reg := theme.Builtin
	if a.schemes != nil {
		reg = a.schemes.Get()
	}
	if cx != nil && cx.Env().OS() == core.OSAndroid {
		if dc, ok := cx.Env().DynamicColors(); ok {
			return reg.WithDynamic(dc)
		}
	}
	return reg
}

// variant is the color scheme variant chosen for the given appearance.
func (a *App) variant(cx *core.Scope, dark bool) theme.Variant {
	reg := a.activeSchemes(cx)
	switch {
	case a.schemes == nil:
		return reg.Lookup("", dark)
	case dark:
		return reg.Lookup(a.darkScheme.Get(), true)
	default:
		return reg.Lookup(a.lightScheme.Get(), false)
	}
}

func (a *App) isDark(cx *core.Scope) bool {
	if a.appearance != nil {
		switch a.appearance.Get() {
		case config.AppearanceLight:
			return false
		case config.AppearanceDark:
			return true
		}
	}
	if cx != nil {
		return cx.Dark()
	}
	return true
}

func (a *App) roles() theme.Roles {
	if a.env.Roles != nil {
		return a.env.Roles()
	}
	cx := a.chatRootScope()
	return kit.RolesFor(a.variant(cx, a.isDark(cx)), a.look(cx))
}

// languageDisplayName names lang in itself, or "Follow system" in the active language for "".
func (a *App) languageDisplayName(cx *core.Scope, lang string) string {
	if lang == "" {
		return locales.LanguageSystem(cx)
	}
	return locales.In(lang).LanguageName()
}

func (a *App) sectionHeader(cx *core.Scope, title func() string, collapsed func() bool, setCollapsed func(bool)) core.Node {
	return a.sectionHeaderWith(cx, title, collapsed, setCollapsed, nil)
}

// sectionHeaderWith is a sectionHeader with an action before its chevron.
func (a *App) sectionHeaderWith(cx *core.Scope, title func() string, collapsed func() bool, setCollapsed func(bool), action core.Node) core.Node {
	chevron := core.Dynamic(func(cx *core.Scope) core.Node {
		ic := lucide.ChevronDown()
		if collapsed() {
			ic = lucide.ChevronRight()
		}
		return core.Icon{
			SVG:   ic,
			Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSubtle},
		}
	})
	var trailing core.Node = chevron
	if action != nil {
		trailing = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10)}, Children: []core.Node{action, chevron}}
	}
	return core.View{
		OnPress: func(core.PressEvent) {
			setCollapsed(!collapsed())
		},
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Padding:        core.Edges{Left: kit.Pt(cx, 10), Top: kit.Pt(cx, 12), Right: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 5)},
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: title,
				Style: core.Style{
					FontSize:   kit.Pt(cx, 12),
					FontWeight: core.FontWeightBold,
					Color:      theme.ColorTextSubtle,
				},
			},
			trailing,
		},
	}
}

func formatSidebarTimestamp(msgs locales.Messages, t time.Time) string {
	return formatSidebarTimestampAt(msgs, t, time.Now())
}

func formatSidebarTimestampAt(msgs locales.Messages, t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	local := t.Local()
	nowLocal := now.Local()
	y1, m1, d1 := local.Date()
	y2, m2, d2 := nowLocal.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return msgs.TimeShort(local)
	}
	yesterday := nowLocal.AddDate(0, 0, -1)
	yy, ym, yd := yesterday.Date()
	if y1 == yy && m1 == ym && d1 == yd {
		return msgs.DateYesterday()
	}
	if nowLocal.Sub(local) > 0 && nowLocal.Sub(local) < 6*24*time.Hour {
		return msgs.DateWeekdayShort(local)
	}
	if y1 == y2 {
		return msgs.DateMonthDay(local)
	}
	return msgs.DateYearMonthDay(local)
}

// formatRoomSubtitle collapses multi-line room topics into a single line
// joined by " | " so the header bar subtitle never wraps across lines.
func formatRoomSubtitle(topic string) string {
	if topic == "" {
		return ""
	}
	normalized := strings.ReplaceAll(topic, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if !strings.ContainsRune(normalized, '\n') {
		return strings.TrimSpace(normalized)
	}
	rawLines := strings.Split(normalized, "\n")
	parts := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, " | ")
}
