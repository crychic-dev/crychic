// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"

	"maunium.net/go/mautrix/id"

	"crychic/internal/connstate"
	"crychic/internal/state"
)

var (
	ErrLockedAccountsPresent = errors.New("cannot change local encryption while accounts locked")
)

type AccountSummary struct {
	Locked, Unlocking bool
	IsGuest           bool
	ID                string
	UserID            id.UserID
	HomeserverURL     string
	DisplayName       string
	AvatarMXC         id.ContentURIString
	LoggedIn          bool
	Verified          bool
	SyncStatus        state.SyncStatus
	ConnState         connstate.State
	Presence          state.PresenceState
	UnreadHighlights  int
	UnreadNotifs      int
	UnreadMessages    int
	InviteCount       int
	Active            bool
}

type AccountNotificationHandler interface {
	OnAccountNotification(Notification)
	OnAccountNotificationsDismissed(accountID string, roomID id.RoomID)
}
