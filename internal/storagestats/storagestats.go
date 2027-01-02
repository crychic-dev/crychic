// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package storagestats reports on the SQLite driver for diagnostics.
package storagestats

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"time"

	"github.com/liustack/sqlite"

	"crychic/internal/applog"
)

// Driver is SQLite, for applog.SetStorageDriver.
var Driver = applog.StorageDriver{
	Name:    "SQLite",
	Version: version,
	Report:  func(pools map[string]sql.DBStats) any { return Collect(pools) },
}

// Report holds the database driver's statistics and the
// database/sql connection pool of each open database.
type Report struct {
	Driver sqlite.Report
	Pools  map[string]sql.DBStats
}

// Collect returns the driver's statistics and pools, the latter keyed
// by database file path. Each path is cut to its directory and base name,
// such as <account>/matrix.db, so the export tells accounts apart without
// naming local directories.
func Collect(pools map[string]sql.DBStats) Report {
	r := sqlite.Stats()
	for i := range r.Files {
		r.Files[i].Path = storagePath(r.Files[i].Path)
	}
	for i := range r.Consumes {
		r.Consumes[i].Path = storagePath(r.Consumes[i].Path)
	}
	cut := make(map[string]sql.DBStats, len(pools))
	for path, st := range pools {
		cut[storagePath(path)] = st
	}
	return Report{Driver: r, Pools: cut}
}

func storagePath(path string) string {
	return filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path))
}

func version() string {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		return ""
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var ver string
	if err := db.QueryRowContext(ctx, "SELECT sqlite_version()").Scan(&ver); err != nil {
		return ""
	}
	return strings.TrimSpace(ver)
}
