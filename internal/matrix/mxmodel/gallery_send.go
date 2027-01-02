// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/event"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/mxrich"
)

// Gallery is a single message. Item order is the order of selection, not
// the order in which the uploads finished.
type Gallery struct {
	Items     []*mxmedia.UploadedMedia
	Caption   mxrich.Draft
	Formatted bool
	Relation  Relation
	Previews  []*event.BeeperLinkPreview
}
