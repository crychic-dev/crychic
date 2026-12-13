// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/config"
	"pingwink/internal/locales"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

type Background struct {
	Busy, Failed func() bool
	Choose       func(config.ChatPattern)
	Import       func()
}

func (o Options) background(cx *core.Scope) core.Node {
	b := o.Background
	title := func() string { return locales.AppearanceChatPattern(cx) }
	var choices []gtk.Choice
	for _, item := range []struct {
		pattern config.ChatPattern
		title   label
	}{
		{config.ChatPatternNone, locales.ChatPatternNone}, {config.ChatPatternGarden, locales.ChatPatternGarden},
		{config.ChatPatternNight, locales.ChatPatternNight}, {config.ChatPatternImage, locales.ChatPatternImage},
	} {
		custom := item.pattern == config.ChatPatternImage
		disabled := func() bool { return b.Choose == nil || custom && b.Import == nil }
		choices = append(choices, gtk.Choice{Key: "pattern-" + string(item.pattern), Label: func() string { return item.title(cx) },
			Checked: func() bool { return o.Values().Pattern == item.pattern }, Disabled: disabled, Choose: func() {
				if disabled() {
					return
				}
				if custom {
					b.Import()
				} else {
					b.Choose(item.pattern)
				}
			}})
	}
	value := func() string {
		for _, c := range choices {
			if c.Checked() {
				return c.Label()
			}
		}
		return locales.ChatPatternNone(cx)
	}
	busy := func() bool { return b.Busy != nil && b.Busy() }
	return core.View{Style: core.Style{Gap: 6}, Busy: busy, Children: []core.Node{
		gtk.Line(cx, title, typography.Heading), gtk.ChoiceMenu(cx, "settings-chat-background", title, value, choices...),
		gtk.Feedback(cx, "background-feedback", func() string {
			if busy() {
				return locales.ModalLoading(cx)
			}
			if b.Failed != nil && b.Failed() {
				return locales.ChatBackgroundImageError(cx)
			}
			return ""
		}),
		core.Show{When: func() bool { return o.Values().Pattern == config.ChatPatternImage }, Then: o.imageOptions},
	}}
}

func (o Options) imageOptions(cx *core.Scope) core.Node {
	fit := func(key string, contain bool, title label) gtk.Choice {
		return o.option(cx, key, title, func(v Values) bool { return v.Image.Contain == contain }, func(p *config.Preferences) { p.ChatImage.Contain = contain })
	}
	slider := func(key string, title label, max int, suffix string, get func(config.ChatImageOptions) int, set func(*config.ChatImageOptions, int)) core.Node {
		return gtk.Slider(cx, key, func() string { return title(cx) }, max, func() int { return get(o.Values().Image) }, func(v int) string { return strconv.Itoa(v) + suffix }, func(v int) {
			if o.Apply != nil {
				o.Apply(func(p *config.Preferences) { set(&p.ChatImage, v) })
			}
		}, func() bool { return o.Apply == nil })
	}
	return gtk.Expanded(cx,
		slider("chat-image-opacity", locales.ChatImageOpacity, 100, "%", func(o config.ChatImageOptions) int { return o.Opacity }, func(o *config.ChatImageOptions, v int) { o.Opacity = v }),
		slider("chat-image-blur", locales.ChatImageBlur, config.MaxChatImageBlur, "", func(o config.ChatImageOptions) int { return o.Blur }, func(o *config.ChatImageOptions, v int) { o.Blur = v }),
		gtk.Choices(cx, "chat-image-fit", func() string { return locales.ChatImageFit(cx) }, fit("chat-image-cover", false, locales.ChatImageCover), fit("chat-image-contain", true, locales.ChatImageContain)),
	)
}
