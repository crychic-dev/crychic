// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package applog

import (
	"database/sql"
	"sync/atomic"
)

// StorageDriver describes the database driver of this build for diagnostics.
type StorageDriver struct {
	Name    string
	Version func() string
	// Report returns the driver's statistics and pools, the connection pool of
	// each open database by its path, in a form that names no local directory.
	Report func(pools map[string]sql.DBStats) any
}

var storageDriver atomic.Pointer[StorageDriver]

// SetStorageDriver says which driver this build opens databases with. Without
// one, diagnostics leave databases out.
func SetStorageDriver(d StorageDriver) { storageDriver.Store(&d) }

// StorageStats returns what Diagnostics.Storage takes, nil without a driver.
func StorageStats(pools map[string]sql.DBStats) any {
	if d := storageDriver.Load(); d != nil {
		return d.Report(pools)
	}
	return nil
}
