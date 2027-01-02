// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package imagepacks

import (
	"testing"

	"crychic/internal/matrix/mxmodel"
)

func TestFilterDiscoveredPacks(t *testing.T) {
	t.Parallel()
	packs := []mxmodel.DiscoverableImagePack{
		{ImagePackSubscription: mxmodel.ImagePackSubscription{Name: "Cats", RoomName: "Art"}},
		{ImagePackSubscription: mxmodel.ImagePackSubscription{Name: "Dogs", RoomName: "Cat Lovers"}, Watched: true},
		{ImagePackSubscription: mxmodel.ImagePackSubscription{Name: "Birds", RoomName: "Nature"}},
	}
	for _, tc := range []struct {
		query string
		count int
	}{
		{"", 3}, {"  CAT  ", 2}, {"nature", 1}, {"nothing", 0},
	} {
		if got := filterDiscoveredPacks(packs, tc.query); len(got) != tc.count {
			t.Errorf("filter %q: %+v", tc.query, got)
		}
	}
}
