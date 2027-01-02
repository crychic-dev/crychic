// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import "crychic/internal/state"

// SearchOrder is the order of the messages a search finds.
type SearchOrder int

const (
	// SearchNewest lists the newest messages first.
	SearchNewest SearchOrder = iota
	// SearchRelevance lists first the messages that fit the query best.
	SearchRelevance
)

// SearchPage is one page of message search results. NextBatch is empty on the
// last page.
type SearchPage struct {
	Hits      []state.SearchHit
	NextBatch string
}
