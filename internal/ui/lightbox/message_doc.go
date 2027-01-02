// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package lightbox

import (
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
)

// Target holds the image currently open in the full-size preview dialog.
type Target struct {
	EventID          id.EventID
	RoomID           id.RoomID
	UploadID         int    // > 0 when previewing a pending composer image upload
	LocalPath        string // local file path when previewing a pending upload
	Data             []byte // in-memory image bytes (e.g. image pack import preview)
	DataKey          string // cache key for Data
	ReadOnly         bool   // hide edit and message-sender chrome
	Gallery          []*Target
	GalleryIndex     int
	MXC              id.ContentURIString
	EncFile          *event.EncryptedFileInfo
	Caption          string
	FormattedCaption string
	Filename         string
	MIME             string
	IsSticker        bool
	IsVideo          bool
	// Thumb names the picture the timeline shows for the message, which
	// stands in while the viewer loads its own.
	Thumb           mxmedia.Ref
	Size            int64
	Width           int
	Height          int
	Sender          id.UserID
	SenderName      string
	SenderAbbr      string
	SenderAvatarMXC id.ContentURIString
	SenderColorIdx  int
	Timestamp       time.Time
}
