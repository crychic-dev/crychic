// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"
)

// CachedMediaKind is what a cached media item was downloaded for.
type CachedMediaKind uint8

const (
	CachedPhotos CachedMediaKind = iota
	CachedVideos
	// CachedAudio covers voice messages and other audio.
	CachedAudio
	CachedFiles
	// CachedStickers covers stickers and custom emoji.
	CachedStickers
	// CachedAvatars covers user, room and space avatars.
	CachedAvatars
	// CachedOther is everything else, such as link preview pictures and
	// media no stored event names.
	CachedOther
	// CachedMediaKinds counts the kinds.
	CachedMediaKinds
)

// MediaUsage is how many cached items take how many bytes.
type MediaUsage struct {
	Count int
	Bytes int64
}

func (u *MediaUsage) Add(bytes int64) {
	u.Count++
	u.Bytes += bytes
}

// RoomMediaUsage is the cached media that a room's messages show.
type RoomMediaUsage struct {
	RoomID id.RoomID
	MediaUsage
}

// MediaCacheUsage breaks the disk media cache down by kind and by room.
type MediaCacheUsage struct {
	Total MediaUsage
	// Limit is the cache's byte budget.
	Limit int64
	Kinds [CachedMediaKinds]MediaUsage
	// Rooms lists the rooms whose messages show cached media, largest
	// first. An item that messages in several rooms show counts in each.
	Rooms []RoomMediaUsage
}
