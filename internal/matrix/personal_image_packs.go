// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"errors"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

const personalImagePackID = "user"

func (s *Service) PersonalImages(ctx context.Context) []state.CustomEmoji {
	if s == nil || s.client == nil || s.client.DB == nil || s.client.Account == nil {
		return nil
	}
	raw := s.cachedImagePackAccountData(ctx, accountDataImagePack, accountDataUserEmotes)
	if p := ParseImagePackForUsage(raw, personalImagePackID, "", ""); p != nil {
		return p.Emojis
	}
	return nil
}

func (s *Service) SavePersonalImage(ctx context.Context, code string, mxc id.ContentURIString, sticker bool, info map[string]any, body string) error {
	entry, err := newImagePackEntry(code, mxc, sticker, info)
	if err != nil {
		return err
	}
	if body != "" {
		entry["body"] = body
	}
	return s.changePersonalImages(ctx, func(images map[string]any) (bool, error) {
		if _, exists := images[code]; exists {
			return false, ErrImagePackShortcodeTaken
		}
		images[code] = entry
		return true, nil
	})
}

func (s *Service) RemovePersonalImage(ctx context.Context, code string) error {
	return s.changePersonalImages(ctx, func(images map[string]any) (bool, error) {
		if _, exists := images[code]; !exists {
			return false, nil
		}
		delete(images, code)
		return true, nil
	})
}

func (s *Service) changePersonalImages(ctx context.Context, change func(map[string]any) (bool, error)) error {
	if s == nil || s.client == nil || s.client.Client == nil || s.client.Account == nil {
		return ErrClientUnavailable
	}
	s.personalImagePackMu.Lock()
	defer s.personalImagePackMu.Unlock()
	var raw json.RawMessage
	typ := accountDataUserEmotes
	for _, candidate := range []event.Type{accountDataImagePack, accountDataUserEmotes} {
		err := s.client.Client.GetAccountData(ctx, candidate.Type, &raw)
		if errors.Is(err, mautrix.MNotFound) {
			raw = nil
			continue
		}
		if err != nil {
			return err
		}
		typ = candidate
		break
	}
	doc := make(map[string]any)
	if len(raw) > 0 {
		var err error
		doc, err = decodeImagePackDocument(raw)
		if err != nil {
			return err
		}
	}
	images := make(map[string]any)
	if value, exists := doc["images"]; exists {
		var ok bool
		images, ok = value.(map[string]any)
		if !ok {
			return ErrImagePackInvalid
		}
	}
	changed, err := change(images)
	if err != nil || !changed {
		return err
	}
	doc["images"] = images
	return s.client.Client.SetAccountData(ctx, typ.Type, doc)
}
