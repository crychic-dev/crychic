// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"regexp"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

var imagePackShortcode = regexp.MustCompile("^[A-Za-z0-9_-]{1,100}$")
var ErrImagePackShortcodeTaken = errors.New("image pack shortcode already exists")

// DeleteRoomImagePack clears a room image pack slot with an empty images map.
func (s *Service) DeleteRoomImagePack(ctx context.Context, room id.RoomID, key string) error {
	if !s.CanImportImagePack(ctx, room) {
		return mautrix.MForbidden
	}
	_, err := s.client.Client.SendStateEvent(ctx, room, stateImagePack, key, map[string]any{"images": map[string]any{}})
	return err
}

func newImagePackEntry(shortcode string, url id.ContentURIString, sticker bool, info map[string]any) (map[string]any, error) {
	if !imagePackShortcode.MatchString(shortcode) || !validPackMXC(url) {
		return nil, ErrImagePackInvalid
	}
	usage := "emoticon"
	if sticker {
		usage = "sticker"
	}
	entry := map[string]any{"url": url, "body": shortcode, "usage": []string{usage}}
	if len(info) > 0 {
		entry["info"] = info
	}
	return entry, nil
}
