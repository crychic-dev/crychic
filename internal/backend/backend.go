// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package backend is what the interface needs from the Matrix side: one account's
// Service, the Accounts that own them, and the Session that ties an account to
// its stores. The interface depends on this package and never on the
// implementation, which internal/matrix provides, so that a platform may run
// the two in different threads.
//
// Each method is documented where internal/matrix implements it.
package backend

import (
	"time"

	"crychic/internal/config"
	"crychic/internal/state"
)

// Service is one account.
type Service interface {
	Account
	People
	Rooms
	Timeline
	Images
	Storage

	Calls() Calls
	Conn() Connection
	Identity() Identity
	// Media is nil for a service without a media cache.
	Media() Media
	Presence() Presence
	RoomState() RoomState
	Trust() Trust
}

// Session is an account with its stores. An account keeps the same Session for
// as long as it is loaded, so sessions compare by identity.
type Session struct {
	ID      string
	Store   *state.Store
	Prefs   *config.AccountPrefsStore
	Cache   ResultCache
	Service Service
}

// ResultCache keeps translations and transcriptions of an account's messages.
type ResultCache interface {
	GetTranslation(key string, now time.Time) (payload []byte, expires time.Time, ok bool)
	PutTranslation(key, roomID, eventID string, payload []byte, expires, now time.Time)
	DeleteMessageTranslations(roomID, eventID string)
	ClearTranslations()

	GetTranscription(key string, now time.Time) (payload []byte, expires time.Time, ok bool)
	PutTranscription(key, roomID, eventID string, payload []byte, expires, now time.Time)
	DeleteMessageTranscriptions(roomID, eventID string)
	DeleteRoomTranscriptions(roomID string) error
	ClearTranscriptions()
}
