// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

type ImagePackSubscription struct {
	RoomID                   id.RoomID
	StateKey, Name, RoomName string
	AvatarMXC                id.ContentURIString
	Count                    int
	Available                bool
}

// DiscoverableImagePack is a valid image pack in a joined room or space.
type DiscoverableImagePack struct {
	ImagePackSubscription
	Watched bool
}
