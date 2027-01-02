// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"bytes"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/liustack/sqlite"
	"go.mau.fi/util/dbutil"

	"crychic/internal/dbguard"
	"crychic/internal/schemaver"
)

func TestReleaseCacheUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  []byte
	}{
		{"plain", nil}, {"encrypted", bytes.Repeat([]byte{1}, 32)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, path := t.Context(), filepath.Join(t.TempDir(), "cache.db")
			dsn := dbguard.FileURI(path, "")
			var raw *sql.DB
			var err error
			if tc.key == nil {
				raw, err = sqlite.Open(dsn)
			} else {
				raw, err = sqlite.OpenEncrypted(dsn, tc.key)
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = raw.Close() })
			old, err := dbutil.NewWithDB(raw, "sqlite3")
			if err != nil {
				t.Fatal(err)
			}
			// Both v0.1.0-beta.3 and v0.1.1 shipped this migration.
			old.UpgradeTable = cacheUpgrades[:1]
			if err := old.Upgrade(ctx); err != nil {
				t.Fatal(err)
			}
			now := time.Now().Truncate(time.Millisecond)
			expires := now.Add(time.Hour)
			if _, err := old.Exec(ctx, `INSERT INTO media_cache VALUES ('mxc://example.org/1','image/png',X'89504E47',4,$1)`, now.UnixMilli()); err != nil {
				t.Fatal(err)
			}
			if _, err := old.Exec(ctx, `INSERT INTO translation_cache VALUES ('k','!room:example.org','$event',CAST('hello' AS BLOB),$1,$2)`, expires.UnixMilli(), now.UnixMilli()); err != nil {
				t.Fatal(err)
			}
			if err := old.Close(); err != nil {
				t.Fatal(err)
			}
			if tc.key != nil {
				if s, err := OpenWithKey(path, 0, bytes.Repeat([]byte{2}, 32)); err == nil {
					_ = s.Close()
					t.Fatal("wrong key accepted")
				}
			}
			if err := CheckFileCurrent(ctx, path, tc.key); !errors.Is(err, schemaver.ErrUpgradePending) {
				t.Fatalf("preflight: %v", err)
			}
			s, err := OpenWithKey(path, 0, tc.key)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s.Close() }()
			if err := CheckFileCurrent(ctx, path, tc.key); err != nil {
				t.Fatal(err)
			}
			if err := dbguard.CheckFileWithKey(ctx, path, tc.key, dbguard.TableCheck{Table: "version", MaxSupported: 1}); !errors.Is(err, schemaver.ErrDatabaseDowngrade) {
				t.Fatalf("old preflight: %v", err)
			}
			var version, compat int
			if err := s.db.QueryRowContext(ctx, "SELECT version,compat FROM version").Scan(&version, &compat); err != nil || version != len(cacheUpgrades) || compat != version {
				t.Fatalf("version=%d compat=%d, err=%v", version, compat, err)
			}
			data, mime, ok, err := s.GetMedia(ctx, "mxc://example.org/1")
			if err != nil || !ok || mime != "image/png" || !bytes.Equal(data, []byte{0x89, 'P', 'N', 'G'}) {
				t.Fatalf("media: ok=%v mime=%q err=%v", ok, mime, err)
			}
			s.PutTranscription("k", "!room:example.org", "$event", []byte("spoken"), expires, now)
			if got, expiry, ok := s.GetTranscription("k", now); !ok || string(got) != "spoken" || !expiry.Equal(expires) {
				t.Fatalf("transcription: %q, %v, %v", got, expiry, ok)
			}
			if got, expiry, ok := s.GetTranslation("k", now); !ok || string(got) != "hello" || !expiry.Equal(expires) {
				t.Fatalf("translation: %q, %v, %v", got, expiry, ok)
			}
		})
	}
}
