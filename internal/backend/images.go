// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

// Images is custom emoji, stickers and the packs they come from.
type Images interface {
	CanImportImagePack(ctx context.Context, roomID id.RoomID) bool
	DeleteRoomImagePack(ctx context.Context, room id.RoomID, key string) error
	DiscoverImagePacks(ctx context.Context) []mxmodel.DiscoverableImagePack
	DownloadRoomImagePack(ctx context.Context, roomID id.RoomID, key string, filename string, dir string, progress func(int64, int64)) (string, error)
	FlushRecentEmoji(ctx context.Context) error
	GetCustomEmojiPacks(ctx context.Context, roomID id.RoomID) []state.CustomEmojiPack
	GetRoomEmotePacks(ctx context.Context, roomID id.RoomID) []mxmodel.RoomEmotePackStatus
	GetRoomImagePackItems(ctx context.Context, roomID id.RoomID, stateKey string) []state.CustomEmoji
	GetStickerPacks(ctx context.Context, roomID id.RoomID) []state.CustomEmojiPack
	ImagePackDiscoveryRevision() uint64
	ImagePackSubscriptions(ctx context.Context) []mxmodel.ImagePackSubscription
	ImportImagePackWithProgress(ctx context.Context, staged *mxmodel.ImagePackImport, report func(mxmodel.ImagePackUploadProgress)) (mxmodel.ImagePackImportResult, error)
	IsImagePackWatched(ctx context.Context, roomID id.RoomID, stateKey string) bool
	PersonalImages(ctx context.Context) []state.CustomEmoji
	PrepareImagePackImport(ctx context.Context, filename string, target mxmodel.ImagePackImportTarget) (*mxmodel.ImagePackImport, error)
	RecordEmojiUse(emojis ...string)
	RemovePersonalImage(ctx context.Context, code string) error
	SavePersonalImage(ctx context.Context, code string, mxc id.ContentURIString, usages []string, info map[string]any, body string) error
	SavePersonalImageFile(ctx context.Context, code string, filePath string, filename string, mimeHint string, usages []string, body string) error
	SetRoomPackWatched(ctx context.Context, roomID id.RoomID, stateKey string, watched bool) error
	SubscribeToDiscoveredPack(ctx context.Context, roomID id.RoomID, stateKey string) error
	SubscribeToRoomPack(ctx context.Context, ref mxmodel.ImageSourcePackRef) error
}
