// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"image"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/config"
	"pingwink/internal/locales"
	"pingwink/internal/matrix"
	"pingwink/internal/ui/runtime"
)

func readStill(path string) (*image.RGBA, error) {
	m, err := matrix.DecodeLocalMedia(path, config.BackgroundEdge)
	if err != nil {
		return nil, err
	}
	if m == nil || m.RGBA == nil {
		return nil, errors.New("expected a raster image")
	}
	return m.RGBA, nil
}

func backgrounds(store *config.PrefsStore) runtime.BackgroundFiles {
	return runtime.BackgroundFiles{
		Restore: store.LoadBackground,
		Pick: func(cx *core.Scope, done func(string, error)) {
			cx.PickFiles(core.PickFilesOptions{Title: locales.ChatPatternImage(cx), Types: []string{"image/*"}}, func(files []core.File, err error) {
				if len(files) == 0 || err != nil {
					done("", err)
					return
				}
				done(files[0].Path, nil)
			})
		},
		Prepare: func(ctx context.Context, path string) (*image.RGBA, func() error, error) {
			pixels, err := readStill(path)
			if err != nil {
				return nil, nil, err
			}
			publish, err := store.StageBackground(ctx, pixels)
			return pixels, publish, err
		},
	}
}
