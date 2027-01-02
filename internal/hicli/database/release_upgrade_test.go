// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package database

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	_ "embed"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liustack/sqlite"
	"go.mau.fi/util/dbutil"

	"crychic/internal/dbguard"
	"crychic/internal/hicli/database/upgrades"
	"crychic/internal/schemaver"
)

//go:embed testdata/legacy_search.sql
var legacySearchSQL string

func openReleaseMatrix(t *testing.T, path string, key []byte, opts ...sqlite.Option) *Database {
	t.Helper()
	dsn := dbguard.FileURI(path, "_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	var raw *sql.DB
	var err error
	if key == nil {
		raw, err = sqlite.Open(dsn, opts...)
	} else {
		raw, err = sqlite.OpenEncrypted(dsn, key, opts...)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	wrapped, err := dbutil.NewWithDB(raw, "sqlite3")
	if err != nil {
		t.Fatal(err)
	}
	return New(wrapped)
}

func seedReleaseMatrix(t *testing.T, path string, key []byte, version int) {
	t.Helper()
	// Only one fixture body has CJK text. Supply its old bigrams on the writer alone.
	legacyText := sqlite.WithFunction("crychic_search_text", 1, func(args []driver.Value) (driver.Value, error) {
		if args[0] == "你好世界" {
			return " 你好 好世 世界 界 ", nil
		}
		return "", nil
	}, sqlite.Deterministic, sqlite.Innocuous)
	db := openReleaseMatrix(t, path, key, legacyText)
	ctx := t.Context()
	// The released v38 bootstrap also installed crychic_search. Restore it
	// after the shared migrations so today's v44 cleanup cannot remove it.
	db.UpgradeTable = upgrades.Table[:version]
	if err := db.Upgrade(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, legacySearchSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `
 INSERT INTO room(room_id,prev_batch) VALUES ('!room:example.org','before'),('!empty:example.org','cursor');
 INSERT INTO event(rowid,room_id,event_id,sender,type,timestamp,content,unsigned,relates_to,relation_type) VALUES
 (1,'!room:example.org','$root','@alice:example.org','m.room.message',100,'{"body":"obsolete"}','{}',NULL,NULL),
 (2,'!room:example.org','$edit','@alice:example.org','m.room.message',200,'{"m.new_content":{"body":"你好世界"}}','{}','$root','m.replace'),
 (3,'!room:example.org','$reply','@bob:example.org','m.room.encrypted',300,'{}','{}','$root','m.thread');
 UPDATE event SET decrypted_type='m.room.message', decrypted='{"body":"decrypted"}' WHERE rowid=3;
 INSERT INTO timeline(rowid,room_id,event_rowid) VALUES (-2,'!room:example.org',1),(7,'!room:example.org',2),(8,'!room:example.org',3);
 INSERT INTO receipt VALUES
 ('!room:example.org','@alice:example.org','m.read','','$reply',333),
 ('!room:example.org','@bob:example.org','m.read','','$root',123),
 ('!room:example.org','@alice:example.org','m.read.private','','$uncached',456);
 `); err != nil {
		t.Fatal(err)
	}
	var ready bool
	if err := db.QueryRow(ctx, `SELECT version=$1 AND compat=$1 AND EXISTS (
		SELECT 1 FROM crychic_search WHERE rowid=1 AND crychic_search MATCH '世界'
	) FROM version`, version).Scan(&ready); err != nil || !ready {
		t.Fatalf("v%d fixture: legacy search ready=%v, err=%v", version, ready, err)
	}
	if version == 43 {
		// v44 will redact this edit, firing the last_edit_rowid search triggers.
		if _, err := db.Exec(ctx, `INSERT INTO event(room_id,event_id,sender,type,timestamp,content,unsigned,relates_to,relation_type) VALUES
 ('!room:example.org','$removed','@alice:example.org','m.room.message',400,'{"m.new_content":{"body":"removed"}}',
 '{"redacted_because":{"type":"m.room.member","event_id":"$kick"}}','$root','m.replace')`); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseMatrixUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version int
		key     []byte
	}{
		{"v0.1.0-beta.3", 43, nil},
		{"v0.1.1", 44, nil},
		{"v0.1.1-encrypted", 44, bytes.Repeat([]byte{1}, 32)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, path := t.Context(), filepath.Join(t.TempDir(), "matrix.db")
			seedReleaseMatrix(t, path, tc.key, tc.version)
			check := dbguard.TableCheck{Table: "version", MaxSupported: len(upgrades.Table)}
			if err := dbguard.CheckFileCurrent(ctx, path, tc.key, check); !errors.Is(err, schemaver.ErrUpgradePending) {
				t.Fatalf("preflight: %v", err)
			}
			db := openReleaseMatrix(t, path, tc.key)
			if err := db.Upgrade(ctx); err != nil {
				t.Fatal(err)
			}
			if err := dbguard.CheckFileCurrent(ctx, path, tc.key, check); err != nil {
				t.Fatal(err)
			}
			if err := dbguard.CheckFileWithKey(ctx, path, tc.key, dbguard.TableCheck{Table: "version", MaxSupported: tc.version}); !errors.Is(err, schemaver.ErrDatabaseDowngrade) {
				t.Fatalf("old preflight: %v", err)
			}
			for _, query := range []string{
				`SELECT version=compat AND version>=47 FROM version`,
				`SELECT count(*)=0 FROM sqlite_schema WHERE name GLOB 'crychic_search*' OR name='timeline'`,
				`SELECT count(*)=1 AND min(rowid)=1 FROM event_search WHERE event_search MATCH '世界'`,
				`SELECT count(*)=1 AND min(rowid)=3 FROM event_search WHERE event_search MATCH 'decrypted'`,
				`SELECT count(*)=0 FROM event_search WHERE event_search MATCH 'obsolete OR removed'`,
				`SELECT count(*)=3 FROM receipt`,
				`SELECT count(*)=1 FROM receipt WHERE user_id='@alice:example.org' AND thread_id='$root' AND event_id='$reply' AND timestamp=333 AND receipt_type='m.read'`,
				`SELECT count(*)=1 FROM receipt WHERE user_id='@bob:example.org' AND thread_id='' AND event_id='$root' AND timestamp=123 AND receipt_type='m.read'`,
				`SELECT count(*)=1 FROM receipt WHERE user_id='@alice:example.org' AND thread_id='' AND event_id='$uncached' AND timestamp=456 AND receipt_type='m.read.private'`,
				`SELECT count(*)=0 FROM pragma_foreign_key_check`,
			} {
				var ok bool
				if err := db.QueryRow(ctx, query).Scan(&ok); err != nil || !ok {
					t.Errorf("%s: %v, err=%v", query, ok, err)
				}
			}
			if tc.version == 43 {
				var redactedBy string
				if err := db.QueryRow(ctx, "SELECT redacted_by FROM event WHERE event_id='$removed'").Scan(&redactedBy); err != nil || redactedBy != "$kick" {
					t.Fatalf("redacted_by=%q, err=%v", redactedBy, err)
				}
			}
			const room = "!room:example.org"
			page, err := db.Timeline.Get(ctx, room, 2, TimelinePos{})
			if err != nil || len(page) != 2 || page[0].ID != "$reply" || page[1].ID != "$edit" {
				t.Fatalf("tail: %v, %v", page, err)
			}
			page, err = db.Timeline.Get(ctx, room, 2, page[1].TimelinePos)
			if err != nil || len(page) != 1 || page[0].ID != "$root" || page[0].TimelinePos.Seq != -2 {
				t.Fatalf("history: %v, %v", page, err)
			}
			gap, err := db.Timeline.GetGapBefore(ctx, room, page[0].TimelinePos)
			if err != nil || gap == nil || gap.PrevBatch != "before" {
				t.Fatalf("history gap: %+v, %v", gap, err)
			}
			empty, err := db.Timeline.GetHeadChunk(ctx, "!empty:example.org")
			if err != nil || empty == nil || empty.PrevBatch != "cursor" || empty.NextChunk.Valid {
				t.Fatalf("empty room gap: %+v, %v", empty, err)
			}
			older := insertTimelineTestEvent(t, db, room, "$older", 50)
			if _, err := db.Timeline.Prepend(ctx, room, []EventRowID{older}); err != nil {
				t.Fatal(err)
			}
			page, err = db.Timeline.Get(ctx, room, 2, page[0].TimelinePos)
			if err != nil || len(page) != 1 || page[0].ID != "$older" {
				t.Fatalf("backfill: %v, %v", page, err)
			}
		})
	}
}

func TestReleaseMatrixUpgradeRetry(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "matrix.db")
	seedReleaseMatrix(t, path, nil, 44)
	db := openReleaseMatrix(t, path, nil)
	if _, err := db.Exec(ctx, `CREATE TEMP TRIGGER interrupt BEFORE UPDATE OF prev_batch ON room BEGIN SELECT RAISE(ABORT,'interrupt v46'); END`); err != nil {
		t.Fatal(err)
	}
	if err := db.Upgrade(ctx); err == nil || !strings.Contains(err.Error(), "interrupt v46") {
		t.Fatalf("interrupted upgrade: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openReleaseMatrix(t, path, nil)
	var intact bool
	if err := db.QueryRow(ctx, `SELECT version=45 AND compat=45 AND (SELECT count(*) FROM timeline)=3 AND NOT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='timeline_chunk') FROM version`).Scan(&intact); err != nil || !intact {
		t.Fatalf("rollback: %v, err=%v", intact, err)
	}
	if err := db.Upgrade(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*)=3 AND count(DISTINCT event_rowid)=3 FROM timeline_item`).Scan(&intact); err != nil || !intact {
		t.Fatalf("retry: %v, err=%v", intact, err)
	}
}
