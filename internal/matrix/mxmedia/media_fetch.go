// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

import (
	"context"

	"crychic/internal/mediacodec"
)

// Decode turns fetched bytes into a Image. An SVG stays a
// document. An animated image of at most maxAnimated bytes stays as bytes
// for native playback (0 plays none). A still picture stays bytes too,
// unless pixels is set: then it decodes to a bitmap within maxEdge (0 keeps
// the full size), and an animation kept as bytes adds its first frame.
func Decode(ctx context.Context, data []byte, maxEdge int, maxAnimated int64, pixels bool) (*Image, error) {
	if mediacodec.IsSVG(data) {
		doc, err := mediacodec.SVGSource(data)
		if err != nil {
			return nil, err
		}
		return &Image{SVG: doc}, nil
	}
	var animated []byte
	if int64(len(data)) <= maxAnimated && mediacodec.IsAnimated(data) {
		if !pixels {
			return &Image{Animated: data}, nil
		}
		animated = data
	}
	if !pixels {
		return &Image{Still: data}, nil
	}
	rgba, err := mediacodec.Decode(ctx, data, maxEdge)
	if err != nil {
		return nil, err
	}
	return &Image{Animated: animated, RGBA: rgba}, nil
}
