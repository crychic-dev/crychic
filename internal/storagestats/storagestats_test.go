// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package storagestats

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liustack/sqlite"

	"crychic/internal/applog"
)

func TestStorageStatsExport(t *testing.T) {
	root := t.TempDir()
	for _, account := range []string{"account-a", "account-b"} {
		if err := os.Mkdir(filepath.Join(root, account), 0o700); err != nil {
			t.Fatal(err)
		}
		db, err := sqlite.Open("file:" + filepath.Join(root, account, "storage-stats.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		if _, err := db.Exec("CREATE TABLE t (v INTEGER)"); err != nil {
			t.Fatal(err)
		}
	}
	pools := map[string]sql.DBStats{filepath.Join(root, "account-a", "storage-stats.db"): {OpenConnections: 1, WaitDuration: 1500 * time.Microsecond}}
	stats := Collect(pools)
	for _, want := range []string{"account-a/storage-stats.db", "account-b/storage-stats.db"} {
		if !slices.ContainsFunc(stats.Driver.Files, func(f sqlite.FileStats) bool { return f.Path == want }) {
			t.Fatalf("files = %+v, want %s", stats.Driver.Files, want)
		}
	}
	if stats.Pools["account-a/storage-stats.db"].OpenConnections != 1 {
		t.Fatalf("pools = %+v, want account-a/storage-stats.db", stats.Pools)
	}

	var buf bytes.Buffer
	if err := (applog.Diagnostics{Storage: stats}).WriteZip(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), root) {
		t.Fatal("export holds the database directory")
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := zr.Open("storage.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Pools map[string]struct{ WaitDuration string }
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if got := report.Pools["account-a/storage-stats.db"].WaitDuration; got != "1.5ms" {
		t.Fatalf("exported wait duration = %q, want 1.5ms", got)
	}
}

func TestVersion(t *testing.T) {
	if version() == "" {
		t.Fatal("no SQLite version")
	}
}
