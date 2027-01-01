// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// AccountModeration is whether a server administrator has locked or
// suspended an account (MSC4323). A locked account is signed out and cannot
// sign in; a suspended one stays signed in but can only read.
type AccountModeration struct {
	Locked    bool
	Suspended bool
}
