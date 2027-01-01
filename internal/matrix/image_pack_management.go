// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"slices"
	"unicode"
	"unicode/utf8"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
)

const (
	ImagePackUsageSticker  = "sticker"
	ImagePackUsageEmoticon = "emoticon"
)

// exportableImagePackShortcode accepts the shortcodes of packs that predate
// the grammar, so they can still be backed up: any but those that break
// :shortcode: parsing or HTML attributes.
func exportableImagePackShortcode(shortcode string) bool {
	if !utf8.ValidString(shortcode) {
		return false
	}
	count := utf8.RuneCountInString(shortcode)
	if count == 0 || count > 100 {
		return false
	}
	for _, r := range shortcode {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
		switch r {
		case ':', '`', '<', '>':
			return false
		}
	}
	return true
}

func normalizeImagePackUsages(usages []string) []string {
	var out []string
	for _, u := range usages {
		if u != ImagePackUsageSticker && u != ImagePackUsageEmoticon {
			continue
		}
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	if len(out) == 0 {
		return []string{ImagePackUsageEmoticon}
	}
	return out
}

// DeleteRoomImagePack clears a room image pack slot with an empty images map.
func (s *Service) DeleteRoomImagePack(ctx context.Context, room id.RoomID, key string) error {
	if !s.CanImportImagePack(ctx, room) {
		return mautrix.MForbidden
	}
	_, err := s.client.Client.SendStateEvent(ctx, room, stateImagePack, key, map[string]any{"images": map[string]any{}})
	return err
}

func newImagePackEntry(shortcode string, url id.ContentURIString, usages []string, info map[string]any) (map[string]any, error) {
	if !mxmodel.ValidImagePackShortcode(shortcode) {
		return nil, mxmodel.ErrImagePackShortcodeInvalid
	}
	if !mxmodel.ValidPackMXC(url) {
		return nil, mxmodel.ErrImagePackInvalid
	}
	entry := map[string]any{"url": url, "body": shortcode, "usage": normalizeImagePackUsages(usages)}
	if len(info) > 0 {
		entry["info"] = info
	}
	return entry, nil
}
