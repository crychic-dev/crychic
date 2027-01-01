// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
)

var (
	// ErrDelayUnsupported means the homeserver cannot schedule events.
	ErrDelayUnsupported = errors.New("this homeserver does not support sending messages later")
	// ErrDelayTooLarge means the delay is over the homeserver's limit.
	ErrDelayTooLarge = errors.New("this homeserver does not allow sending that far ahead")
	// ErrTooManyScheduled means the account already has as many scheduled
	// events as the homeserver allows.
	ErrTooManyScheduled = errors.New("too many messages are already scheduled")
	// ErrDelayNotFound means the homeserver no longer knows the
	// delayed event: it was never scheduled by this account, or its record
	// has expired.
	ErrDelayNotFound = errors.New("the scheduled message no longer exists")
	// ErrDelayFinalised means the delayed event was already sent or
	// cancelled, so the action conflicts with what happened to it.
	ErrDelayFinalised = errors.New("the scheduled message was already sent or cancelled")
)
