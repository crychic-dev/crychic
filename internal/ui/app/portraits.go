// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"

	"pingwink/internal/matrix"
	"pingwink/internal/ui/components/avatar"
)

type portraits struct{ account *matrix.SignIn }

func (p portraits) Peek(r avatar.Request) *avatar.Picture {
	return picture(p.account.PeekAvatar(r.URI, r.Pixels))
}

func (p portraits) Fetch(ctx context.Context, r avatar.Request) *avatar.Picture {
	m, err := p.account.FetchAvatar(ctx, r.URI, r.Pixels)
	if err != nil {
		return nil
	}
	return picture(m)
}

func picture(m *matrix.MediaImage) *avatar.Picture {
	switch {
	case m == nil:
		return nil
	case m.RGBA != nil:
		return &avatar.Picture{Pixels: m.RGBA}
	case len(m.Still) > 0:
		return &avatar.Picture{Still: m.Still}
	case len(m.SVG) > 0:
		return &avatar.Picture{Vector: m.SVG}
	case len(m.Animated) > 0:
		return &avatar.Picture{Still: m.Animated}
	default:
		return nil
	}
}
