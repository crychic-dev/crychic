// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package settingsdb

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/liustack/sqlite"
	"go.mau.fi/util/dbutil"

	"crychic/internal/accountreg"
	"crychic/internal/dbguard"
	"crychic/internal/schemaver"
)

func openTestDB(t *testing.T, dir string) *DB {
	t.Helper()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestSettingsDBUpgradeV1ToV2(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, settingsDBFile) + "?_pragma=journal_mode(WAL)"
	raw, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	v1, err := dbutil.NewWithDB(raw, "sqlite3")
	if err != nil {
		_ = raw.Close()
		t.Fatal(err)
	}
	v1.UpgradeTable = dbutil.BuildUpgradeTable().With(settingsUpgradeV1).Finish()
	if err := v1.Upgrade(ctx); err != nil {
		_ = v1.Close()
		t.Fatal(err)
	}
	for _, r := range []struct{ scope, key, val string }{
		{accountreg.GlobalScope, "appearance.language", `"de"`},
		{accountreg.GlobalScope, "state.call_peers", `{"@alice:example.org":{"volume":0.5,"muted":true}}`},
		{"acc1", "notifications.rooms", `{"!r1:example.org":"off","!r2:example.org":"mentions"}`},
		{"acc1", "translation.rooms", `{"!r1:example.org":{"auto_translate":true}}`},
		{"acc1", "state.sidebar.sections", `{"!s1:example.org":{"rooms_collapsed":true}}`},
		{"acc2", "notifications.rooms", `not-json`},
	} {
		if _, err := v1.Exec(ctx, `INSERT INTO setting (scope, key, value) VALUES ($1, $2, $3)`, r.scope, r.key, r.val); err != nil {
			_ = v1.Close()
			t.Fatal(err)
		}
	}
	if err := v1.Close(); err != nil {
		t.Fatal(err)
	}

	db := openTestDB(t, dir)
	globalRows, err := db.Rows(ctx, accountreg.GlobalScope)
	if err != nil || string(globalRows["appearance.language"]) != `"de"` || globalRows["state.call_peers"] != nil {
		t.Fatalf("globalRows = %v, err = %v", globalRows, err)
	}
	globalEntries, err := db.Entries(ctx, accountreg.GlobalScope)
	if err != nil || string(globalEntries["state.call_peers"]["@alice:example.org"]) != `{"volume":0.5,"muted":true}` {
		t.Fatalf("globalEntries = %v, err = %v", globalEntries, err)
	}
	accRows, err := db.Rows(ctx, "acc1")
	if err != nil || len(accRows) != 0 {
		t.Fatalf("acc1 rows should be moved: %v, %v", accRows, err)
	}
	accEntries, err := db.Entries(ctx, "acc1")
	if err != nil ||
		string(accEntries["notifications.rooms"]["!r1:example.org"]) != `"off"` ||
		string(accEntries["notifications.rooms"]["!r2:example.org"]) != `"mentions"` ||
		string(accEntries["translation.rooms"]["!r1:example.org"]) != `{"auto_translate":true}` ||
		string(accEntries["state.sidebar.sections"]["!s1:example.org"]) != `{"rooms_collapsed":true}` {
		t.Fatalf("acc1 entries = %v, err = %v", accEntries, err)
	}
	badRows, err := db.Rows(ctx, "acc2")
	if err != nil || string(badRows["notifications.rooms"]) != "not-json" {
		t.Fatalf("invalid row should be left untouched: %v, %v", badRows, err)
	}
	if err := db.DeleteOtherAccounts(ctx, []string{"acc2"}); err != nil {
		t.Fatal(err)
	}
	if left, _ := db.Entries(ctx, "acc1"); len(left) != 0 {
		t.Fatalf("DeleteOtherAccounts left setting_entry rows: %v", left)
	}
}

func TestSettingsUpgradesStrictCompat(t *testing.T) {
	dbguard.AssertStrictCompat(t, settingsUpgrades)
}

func TestOpenSettingsDBRejectsNewerVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, settingsDBFile)
	raw, err := sqlite.Open("file:" + filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(t.Context(), "CREATE TABLE version (version INTEGER, compat INTEGER); INSERT INTO version VALUES (99, 1);"); err != nil {
		_ = raw.Close()
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); !errors.Is(err, schemaver.ErrDatabaseDowngrade) {
		t.Fatalf("Open future = %v, want ErrDatabaseDowngrade", err)
	}
}
