// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"context"
	"image"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/application/settings"
	"pingwink/internal/config"
	"pingwink/internal/ui/features/chat/history"
	"pingwink/internal/ui/features/settings/appearance"
)

// BackgroundFiles is supplied by the window. A scene with no files can
// still choose patterns, but cannot reach a native picker or private copy.
type BackgroundFiles struct {
	Restore func() (*image.RGBA, error)
	Pick    func(*core.Scope, func(string, error))
	Prepare func(context.Context, string) (*image.RGBA, func() error, error)
}

type backdrop struct {
	files   BackgroundFiles
	view    *core.Signal[history.Background]
	missing *core.Signal[bool]
}

func newBackdrop(cx *core.Scope, p config.Preferences, files BackgroundFiles) *backdrop {
	b := &backdrop{files: files, view: core.NewSignal(cx, history.Background{Pattern: p.ChatPattern, Options: p.ChatImage}), missing: core.NewSignal(cx, false)}
	if p.ChatPattern == config.ChatPatternImage && files.Restore != nil {
		go func() {
			pixels, err := files.Restore()
			cx.Post(func() {
				v := b.view.GetUntracked()
				// A later import owns its own pixels, even with the same filename.
				if v.Pattern != config.ChatPatternImage || v.Pixels != nil {
					return
				}
				if err != nil || pixels == nil {
					b.missing.Set(true)
					return
				}
				v.Pixels = pixels
				b.view.Set(v)
			})
		}()
	}
	return b
}

func (b *backdrop) reflect(p config.Preferences) {
	v := b.view.GetUntracked()
	v.Pattern, v.Options = p.ChatPattern, p.ChatImage
	if v.Pattern != config.ChatPatternImage {
		v.Pixels = nil
		b.missing.Set(false)
	}
	b.view.Set(v)
}

func (b *backdrop) controls(cx *core.Scope, live func() bool, apply func(func(*config.Preferences))) appearance.Background {
	// Context follows the current event owner. Capture the visit now, before
	// the short-lived menu item can become the owner of a file request.
	visit := cx.Context()
	var requests settings.Background
	cx.Cleanup(requests.Cancel)
	busy, failed := core.NewSignal(cx, false), core.NewSignal(cx, false)
	controls := appearance.Background{Busy: busy.Get, Failed: func() bool { return failed.Get() || b.missing.Get() }}
	if apply == nil {
		return controls
	}
	selectPattern := func(pattern config.ChatPattern) {
		apply(func(p *config.Preferences) { p.ChatPattern = pattern })
	}
	controls.Choose = func(pattern config.ChatPattern) {
		if !live() {
			return
		}
		requests.Cancel()
		busy.Set(false)
		failed.Set(false)
		selectPattern(pattern)
	}
	if b.files.Pick == nil || b.files.Prepare == nil {
		return controls
	}
	controls.Import = func() {
		if !live() {
			return
		}
		req := requests.Begin(visit)
		failed.Set(false)
		busy.Set(true)
		current := func() bool { return requests.Current(req) && live() }
		finish := func(pixels *image.RGBA, publish func() error, err error) {
			if !requests.Current(req) {
				return
			}
			busy.Set(false)
			if !live() {
				requests.Cancel()
				return
			}
			if err != nil || pixels == nil || publish == nil {
				requests.Cancel()
				failed.Set(err != nil)
				return
			}
			accepted, err := requests.Finish(req, publish)
			if !accepted {
				return
			}
			if err != nil {
				failed.Set(true)
				return
			}
			b.missing.Set(false)
			b.view.Update(func(v history.Background) history.Background { v.Pixels = pixels; return v })
			selectPattern(config.ChatPatternImage)
		}
		b.files.Pick(cx, func(path string, err error) {
			if path == "" || err != nil || !current() {
				finish(nil, nil, err)
				return
			}
			go func() {
				pixels, publish, err := b.files.Prepare(req.Context, path)
				cx.Post(func() { finish(pixels, publish, err) })
			}()
		})
	}
	return controls
}
