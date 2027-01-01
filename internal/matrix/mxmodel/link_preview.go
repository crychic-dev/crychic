// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"net/url"
	"strings"

	"maunium.net/go/mautrix/event"

	"crychic/internal/matrix/mxlink"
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

// PreviewCandidateURL picks the first web link in a text message's body
// for the homeserver to preview. Matrix permalinks already render as pills.
func PreviewCandidateURL(msgType, body string) string {
	switch event.MessageType(msgType) {
	case event.MsgText, event.MsgNotice, event.MsgEmote:
	default:
		return ""
	}
	for _, loc := range PlainURLRe.FindAllStringIndex(body, -1) {
		raw := body[loc[0]:loc[1]]
		if u, err := url.Parse(raw); err == nil && u.Host != "" && !mxlink.IsPermalinkURL(u) {
			return raw
		}
	}
	return ""
}
