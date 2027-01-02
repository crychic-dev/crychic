// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package localsecurity

// The migration journal belongs with matrix.db, not preferences: resetting
// preferences must never switch a database back to plaintext.
type DatabaseMode string

const (
	DatabasePlain          DatabaseMode = "plain"
	DatabaseEncrypted      DatabaseMode = "encrypted"
	DatabaseEnablePending  DatabaseMode = "enable"
	DatabaseDisablePending DatabaseMode = "disable"
)

func (mode DatabaseMode) Pending() bool {
	return mode == DatabaseEnablePending || mode == DatabaseDisablePending
}
