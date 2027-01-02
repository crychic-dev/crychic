// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"crychic/internal/config"
	"crychic/internal/state"
)

func TestStickerVisibilityAlsoFiltersSearchAndRecent(t *testing.T) {
	t.Parallel()
	a, _, driver := newInviteTestApp(t, 1024, 740, nil)
	wave := state.CustomEmoji{Shortcode: "wave", URL: "mxc://example.org/shared"}
	personal := state.CustomEmojiPack{ID: "user", Emojis: []state.CustomEmoji{wave}}
	subscribed := state.CustomEmojiPack{ID: "subscribed", RoomID: "!cats:example.org", StateKey: "cats", Emojis: []state.CustomEmoji{wave}}
	packs := []state.CustomEmojiPack{personal, subscribed}
	recent := []config.RecentCustomItem{{URL: string(wave.URL), Shortcode: wave.Shortcode, PackRoom: string(subscribed.RoomID), PackKey: subscribed.StateKey}, {URL: string(wave.URL), Shortcode: wave.Shortcode}}
	driver.Post(func() { a.setStickerPackHidden(subscribed.RoomID, subscribed.StateKey, true) })
	driver.Settle()
	visible := a.visiblePickerPacks(packs)
	if len(visible) != 1 || visible[0].ID != personal.ID {
		t.Fatalf("visible: %+v", visible)
	}
	if got := availableRecentImages(visible, recent); len(got) != 1 || got[0].PackRoom != "" {
		t.Fatalf("recent: %+v", got)
	}
	if rows := buildPickerGridRows(visible, nil, "wave", 4, false); len(rows) != 2 || rows[1].pack.ID != personal.ID {
		t.Fatalf("search: %+v", rows)
	}
	driver.Post(func() { a.setStickerPackHidden(subscribed.RoomID, subscribed.StateKey, false) })
	driver.Settle()
	if got := a.visiblePickerPacks(packs); len(got) != 2 {
		t.Fatalf("show: %+v", got)
	}
}
