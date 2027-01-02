// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
	"time"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
)

// Storage is what the account keeps on this device, and its limits.
type Storage interface {
	ClearAllHistory(ctx context.Context) (int64, error)
	ClearCachedMediaKind(ctx context.Context, kind mxmodel.CachedMediaKind) (int64, error)
	ClearMediaCache(ctx context.Context) error
	ClearMediaMemoryCache()
	ClearRoomCachedMedia(ctx context.Context, roomID id.RoomID) (int64, error)
	ClearRoomHistory(ctx context.Context, roomID id.RoomID) (int64, error)
	HistoryCacheUsage(ctx context.Context) (mxmodel.HistoryCacheUsage, error)
	MediaCacheUsage(ctx context.Context) (mxmodel.MediaCacheUsage, error)
	MediaMemoryStats() mxmedia.MemoryStats
	SetHistoryMaxAge(maxAge time.Duration)
	SetKeepSentMedia(keep bool)
	SetMediaCacheMaxAge(maxAge time.Duration)
	SetMediaCacheMaxBytes(maxBytes int64)
	SetMediaMemoryLimits(maxItems int, maxBytes int64)
}
