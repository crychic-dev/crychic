// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"encoding/json/jsontext"

	"maunium.net/go/mautrix/id"
)

type ImagePackImportTarget struct {
	RoomID id.RoomID
	// A nil key creates a pack; an empty but present key replaces the default slot.
	ReplaceKey *string
}

type ImagePackImportPreview struct {
	Name, PreviousName       string
	Encrypted, Replace       bool
	Added, Replaced, Removed []string
	Before, After            map[string]ImagePackPreviewImage
}

// ImagePackPreviewImage identifies an original MXC or a validated ZIP member.
type ImagePackPreviewImage struct {
	MXC  id.ContentURIString
	Data []byte
	MIME string
}

type ImagePackUploadProgress struct {
	Sent, Total int64
	Publishing  bool
}

const (
	// MaxImagePackArchiveBytes includes the ZIP directory and manifest.
	MaxImagePackArchiveBytes = ImagePackMediaLimit + (2 << 20)
)

// ImagePackImport is a pack read from a file, ready to upload and publish.
type ImagePackImport struct {
	RoomID   id.RoomID
	StateKey string
	Manifest jsontext.Value
	Media    map[string]ImagePackMedia
	Fields   []ImagePackMediaField
	Preview  ImagePackImportPreview
}

type ImagePackMedia struct {
	Data []byte
	MIME string
}

type ImagePackMediaField struct{ Shortcode, Key, Name string }

// ImagePackImportResult names the pack an import published.
type ImagePackImportResult struct {
	RoomID   id.RoomID
	StateKey string
	EventID  id.EventID
}
