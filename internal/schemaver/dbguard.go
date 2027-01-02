// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package schemaver

import (
	"errors"
	"fmt"
)

// ErrDatabaseDowngrade reports that a database on disk has a schema version
// newer than this build supports.
var ErrDatabaseDowngrade = errors.New("database schema version is newer than this build supports")

// ErrUpgradePending reports that a database on disk has a schema version
// older than this build's, which opening it would upgrade.
var ErrUpgradePending = errors.New("database schema waits for an upgrade")

// DowngradeError describes a database created or upgraded by a newer build.
type DowngradeError struct {
	Path         string
	Table        string
	Stored       int
	MaxSupported int
}

func (e *DowngradeError) Error() string {
	return fmt.Sprintf("%s: %s (%s) is at v%d, this build supports up to v%d",
		ErrDatabaseDowngrade, e.Path, e.Table, e.Stored, e.MaxSupported)
}

func (e *DowngradeError) Unwrap() error {
	return ErrDatabaseDowngrade
}
