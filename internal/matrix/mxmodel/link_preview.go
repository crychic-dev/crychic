// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"

	"maunium.net/go/mautrix/event"

	"crychic/internal/state"
)

// LinkPreviewFromEvent keeps a preview only when it has text to show; an
// image alone does not tell the reader what the link is.
func LinkPreviewFromEvent(p *event.LinkPreview, matchedURL string) *state.LinkPreview {
	if p == nil {
		return nil
	}
	title := strings.TrimSpace(p.Title)
	desc := strings.TrimSpace(p.Description)
	if title == "" && desc == "" {
		return nil
	}
	return &state.LinkPreview{
		URL:         matchedURL,
		Title:       title,
		Description: desc,
		SiteName:    strings.TrimSpace(p.SiteName),
		ImageMXC:    p.ImageURL,
		ImageMime:   p.ImageType,
		ImageWidth:  int(p.ImageWidth),
		ImageHeight: int(p.ImageHeight),
	}
}

// LinkPreviewState converts a bundled preview for display.
func LinkPreviewState(b *event.BeeperLinkPreview) *state.LinkPreview {
	if b == nil {
		return nil
	}
	p := LinkPreviewFromEvent(&b.LinkPreview, b.MatchedURL)
	if p == nil {
		return nil
	}
	if enc := b.ImageEncryption; enc != nil && enc.URL != "" {
		p.ImageFile = enc
		p.ImageMXC = enc.URL
	}
	return p
}
