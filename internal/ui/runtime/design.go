// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/appearance"
	"pingwink/internal/config"
	"pingwink/internal/ui/design/gtk"
	paint "pingwink/internal/ui/foundation/color"
)

// Desktop is supplied only by the window. A missing source stays absent.
type Desktop struct {
	Native  appearance.Source
	Toolkit func(post func(func()), send func(appearance.Snapshot)) func()
}

func BindDesign(cx *core.Scope, desktop Desktop, prefs *config.PrefsStore) gtk.Design {
	native := core.NewSignal(cx, appearance.Snapshot{})
	toolkit := core.NewSignal(cx, appearance.Snapshot{})
	cx.Cleanup(appearance.Subscribe(desktop.Native, cx.Post, native.Set))
	if desktop.Toolkit != nil {
		cx.Cleanup(desktop.Toolkit(cx.Post, toolkit.Set))
	}
	p := prefs.Get()
	source := core.NewSignal(cx, paint.Active(p))
	blur := core.NewSignal(cx, p.Blur)
	animations := core.NewSignal(cx, p.Animations)
	mode := core.NewSignal(cx, p.Appearance)
	language := core.NewSignal(cx, p.Language)
	memory := core.NewSignal(cx, p.MemoryCacheMB)
	cx.Cleanup(prefs.Subscribe(func(config.Preferences) {
		cx.Post(func() {
			latest := prefs.Get()
			source.Set(paint.Active(latest))
			mode.Set(latest.Appearance)
			blur.Set(latest.Blur)
			animations.Set(latest.Animations)
			language.Set(latest.Language)
			memory.Set(latest.MemoryCacheMB)
		})
	}))
	cx.SetLocale(p.Language)
	cx.Effect(func() { cx.SetLocale(language.Get()) })
	cx.Effect(func() { cx.SetImageCacheLimit(int64(memory.Get()) << 20) })
	env := cx.Env()
	dark := core.NewMemo(cx, func() bool {
		switch mode.Get() {
		case config.AppearanceLight:
			return false
		case config.AppearanceDark:
			return true
		}
		return preferred(native.Get().Dark, toolkit.Get().Dark, env.Dark())
	})
	motion := core.NewMemo(cx, func() bool {
		return !animations.Get() || env.ReduceMotion() || preferred(native.Get().ReduceMotion, toolkit.Get().ReduceMotion, false)
	})
	facts := core.NewMemo(cx, func() paint.SystemFacts {
		portal, tk := native.Get(), toolkit.Get()
		accent, _ := env.SystemAccent()
		return paint.SystemFacts{
			Accent:             opaque(portal.Accent, tk.Accent, accent),
			HighContrast:       env.IncreaseContrast() || preferred(portal.HighContrast, tk.HighContrast, false),
			ReduceTransparency: preferred(portal.ReduceTransparency, tk.ReduceTransparency, false),
		}
	})
	// Manual seeds ignore desktop pigments but not accessibility requests.
	sampled := core.NewMemo(cx, func() paint.SystemFacts {
		f := facts.Get()
		if source.Get().Seed != 0 {
			f.Accent = 0
		}
		return f
	})
	pair := core.NewMemo(cx, func() paint.Pair { return source.Get().Resolve(sampled.Get()) })
	d := gtk.NewDesign(cx, pair.Get, dark.Get, motion.Get)
	d.Blur = blur.Get
	return d
}

func preferred(portal, toolkit appearance.Preference, fallback bool) bool {
	for _, v := range []appearance.Preference{portal, toolkit} {
		switch v {
		case appearance.On:
			return true
		case appearance.Off:
			return false
		}
	}
	return fallback
}

func opaque(values ...core.Color) core.Color {
	for _, c := range values {
		if byte(c) == 255 {
			return c
		}
	}
	return 0
}
