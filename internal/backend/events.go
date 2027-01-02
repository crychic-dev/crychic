// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
)

// Event is something that happened to the accounts of this device. Events are
// plain values, so that they can cross to an interface in another thread.
type Event interface{ accountEvent() }

type (
	// AccountChanged says that an account's state changed, or with no
	// AccountID that the list of accounts did.
	AccountChanged struct{ AccountID string }
	// ActiveAccountChanged names the account now in use, "" for none.
	ActiveAccountChanged struct{ Previous, AccountID string }
	// SessionsReloaded says that every Session was replaced, with the same
	// account in use.
	SessionsReloaded struct{}
	// SessionExpired says that the server signed the account out. The account
	// stays with its data.
	SessionExpired struct {
		AccountID string
		UserID    id.UserID
	}
	// Notified asks to show a notification.
	Notified struct{ Notification mxmodel.Notification }
	// NotificationsDismissed asks to close what a room notified of.
	NotificationsDismissed struct {
		AccountID string
		RoomID    id.RoomID
	}
)

func (AccountChanged) accountEvent()         {}
func (ActiveAccountChanged) accountEvent()   {}
func (SessionsReloaded) accountEvent()       {}
func (SessionExpired) accountEvent()         {}
func (Notified) accountEvent()               {}
func (NotificationsDismissed) accountEvent() {}
