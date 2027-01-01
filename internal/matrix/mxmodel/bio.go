// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// UserBio carries display text and, only for the current account, editable input.
type UserBio struct {
	HTML       string
	PlainText  string
	EditSource string
}
