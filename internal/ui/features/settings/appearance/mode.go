// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"pingwink/internal/config"
	"pingwink/internal/locales"
	"pingwink/internal/ui/design/gtk"
)

// Values contains only the fields shown in this visit. Each action edits
// one property on the latest preferences, never writes this snapshot back.
type Values struct {
	Mode                     config.AppearanceMode
	Manual, Blur, Animations bool
	Seed                     uint32
	Language                 string
	Pattern                  config.ChatPattern
	Image                    config.ChatImageOptions
}

func From(p config.Preferences) Values {
	return Values{Mode: p.Appearance, Manual: p.ManualColor, Seed: p.Seed, Blur: p.Blur, Animations: p.Animations, Language: p.Language, Pattern: p.ChatPattern, Image: p.ChatImage}
}

type Options struct {
	Background Background
	Values     func() Values
	Apply      func(func(*config.Preferences))
}

type label func(*core.Scope) string

func name(s string) label { return func(*core.Scope) string { return s } }

func (o Options) option(cx *core.Scope, key string, title label, selected func(Values) bool, edit func(*config.Preferences)) gtk.Choice {
	return gtk.Choice{Key: key, Label: func() string { return title(cx) }, Checked: func() bool { return selected(o.Values()) },
		Disabled: func() bool { return o.Apply == nil }, Choose: func() {
			if o.Apply != nil && !selected(o.Values()) {
				o.Apply(edit)
			}
		}}
}

func (o Options) Page(cx *core.Scope) core.Node {
	mode := func(key string, v config.AppearanceMode, title label) gtk.Choice {
		return o.option(cx, key, title, func(a Values) bool { return a.Mode == v }, func(p *config.Preferences) { p.Appearance = v })
	}
	language := func(key, tag string, title label) gtk.Choice {
		return o.option(cx, key, title, func(a Values) bool { return a.Language == tag }, func(p *config.Preferences) { p.Language = tag })
	}
	disabled := func() bool { return o.Apply == nil }
	effect := func(key string, icon *core.SVG, title, hint label, get func(Values) bool, set func(*config.Preferences, bool)) core.Node {
		return gtk.Switch(cx, key, icon, func() string { return title(cx) }, func() string { return hint(cx) }, func() bool { return get(o.Values()) }, func(b bool) {
			if o.Apply != nil {
				o.Apply(func(p *config.Preferences) { set(p, b) })
			}
		}, disabled)
	}
	return core.View{Style: core.Style{Gap: 16, Padding: core.All(3)}, Children: []core.Node{
		gtk.Choices(cx, "appearance-mode", func() string { return locales.AppearanceMode(cx) }, mode("mode-system", config.AppearanceSystem, locales.AppearanceFollowDesktop), mode("mode-light", config.AppearanceLight, locales.AppearanceLight), mode("mode-dark", config.AppearanceDark, locales.AppearanceDark)),
		o.colors(cx),
		o.background(cx),
		gtk.Group(cx,
			effect("blur", lucide.Droplets(), locales.EffectBlur, locales.EffectBlurHint, func(v Values) bool { return v.Blur }, func(p *config.Preferences, v bool) { p.Blur = v }),
			effect("animations", lucide.Sparkles(), locales.EffectMotion, locales.EffectMotionHint, func(v Values) bool { return v.Animations }, func(p *config.Preferences, v bool) { p.Animations = v })),
		gtk.Choices(cx, "language", func() string { return locales.Language(cx) },
			language("language-auto", "", locales.LanguageSystem),
			language("language-en", "en", name(locales.In("en").LanguageName())),
			language("language-zh", "zh-Hans", name(locales.In("zh-Hans").LanguageName()))),
	}}
}
