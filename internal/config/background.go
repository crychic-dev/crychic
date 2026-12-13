// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

const BackgroundEdge = 3072

// BackgroundPath is the only restore source. Never persist a picker path.
func (s *PrefsStore) BackgroundPath() string {
	if s.configDir == "" {
		return ""
	}
	return filepath.Join(s.configDir, "chat-background.png")
}

// LoadBackground reads only the normalized PNG. A compressed photograph
// may grow beyond the original picker's byte limit when saved losslessly.
func (s *PrefsStore) LoadBackground() (*image.RGBA, error) {
	path := s.BackgroundPath()
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a background file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, actual) {
		return nil, errors.New("background file replaced")
	}
	// Four bytes per pixel plus headroom for filter bytes and PNG framing.
	const limit = 4*BackgroundEdge*BackgroundEdge + (1 << 20)
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("oversized background file")
	}
	header, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if max(header.Width, header.Height) > BackgroundEdge {
		return nil, errors.New("oversized background image")
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if rgba, ok := src.(*image.RGBA); ok {
		return rgba, nil
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst, nil
}

// StageBackground prepares a private still off-thread. Cancel the request
// to abandon it, even if the owning queue never runs its completion.
func (s *PrefsStore) StageBackground(ctx context.Context, pixels *image.RGBA) (func() error, error) {
	dst := s.BackgroundPath()
	if dst == "" || pixels == nil || max(pixels.Rect.Dx(), pixels.Rect.Dy()) > BackgroundEdge {
		return nil, errors.New("missing background destination or pixels")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.configDir, 0700); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(s.configDir, ".chat-background-*.png")
	if err != nil {
		return nil, err
	}
	tmp := f.Name()
	remove := func() { _ = os.Remove(tmp) }
	err = png.Encode(f, pixels)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		remove()
		return nil, err
	}
	stop := context.AfterFunc(ctx, remove)
	return func() error {
		if !stop() {
			return context.Canceled
		}
		if err := ctx.Err(); err != nil {
			remove()
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			remove()
			return err
		}
		return nil
	}, nil
}
