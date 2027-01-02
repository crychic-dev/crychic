// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package settingsdb

import (
	"bytes"
	"crychic/internal/config"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/liustack/sqlite"
	"go.mau.fi/util/dbutil"

	"crychic/internal/accountreg"
	"crychic/internal/dbguard"
	"crychic/internal/keywrap"
	"crychic/internal/schemaver"
)

func TestReleaseSettingsUpgrade(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	path := filepath.Join(dir, settingsDBFile)
	raw, err := sqlite.Open(dbguard.FileURI(path, "_pragma=journal_mode(WAL)"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	wrapped, err := dbutil.NewWithDB(raw, "sqlite3")
	if err != nil {
		t.Fatal(err)
	}
	// v0.1.0-beta.3 and v0.1.1 share the first eight steps.
	wrapped.UpgradeTable = settingsUpgrades[:8]
	if err := wrapped.Upgrade(ctx); err != nil {
		t.Fatal(err)
	}
	old := &DB{db: wrapped}
	reg := accountreg.Registry{ActiveAccountID: "bob", Accounts: []accountreg.Entry{
		{ID: "alice", UserID: "@alice:example.org"}, {ID: "bob", UserID: "@bob:example.org"},
	}}
	if err := old.SaveAccountRegistry(ctx, reg); err != nil {
		t.Fatal(err)
	}
	if _, err := wrapped.Exec(ctx, `
 INSERT INTO setting_import VALUES ('alice',1),('bob',1);
 INSERT INTO setting VALUES ('alice','notifications.enabled','false'),('bob','notifications.sound','false');
 INSERT INTO database_encryption VALUES ('','encrypted'),('alice','encrypted'),('bob','enable');
 `); err != nil {
		t.Fatal(err)
	}
	vault, vaultKey := testVault(t, "test passphrase")
	root := bytes.Repeat([]byte{1}, keywrap.KeySize)
	wrap, err := keywrap.WrapAccountKey(vaultKey, root, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if err := old.EnablePassphraseVault(ctx, vault, map[string][]byte{"alice": wrap}); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	if err := CheckCurrent(ctx, dir); !errors.Is(err, schemaver.ErrUpgradePending) {
		t.Fatalf("preflight: %v", err)
	}
	db := openTestDB(t, dir)
	if err := CheckCurrent(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if err := dbguard.CheckFile(ctx, path, dbguard.TableCheck{Table: "version", MaxSupported: 8}); !errors.Is(err, schemaver.ErrDatabaseDowngrade) {
		t.Fatalf("old preflight: %v", err)
	}
	var version, compat int
	if err := db.db.QueryRow(ctx, "SELECT version,compat FROM version").Scan(&version, &compat); err != nil || version != len(settingsUpgrades) || compat != version {
		t.Fatalf("version=%d compat=%d, err=%v", version, compat, err)
	}
	got, found, err := db.AccountRegistry(ctx)
	if err != nil || !found || got.ActiveAccountID != reg.ActiveAccountID || !slices.Equal(got.Accounts, reg.Accounts) {
		t.Fatalf("registry: %+v, found=%v, err=%v", got, found, err)
	}
	for _, account := range reg.Accounts {
		prefs, err := config.OpenAccountPrefsStore(ctx, db, account.ID, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		p := prefs.Get()
		if p.Notifications.Enabled != (account.ID == "bob") || p.Notifications.Sound != (account.ID == "alice") || p.PushReceipt != "" {
			t.Errorf("%s: unexpected notification preferences", account.ID)
		}
	}
	for scope, want := range map[string]string{accountreg.GlobalScope: "encrypted", "alice": "encrypted", "bob": "enable"} {
		if mode, err := db.DatabaseMode(ctx, scope); err != nil || mode != want {
			t.Errorf("%s: mode=%q, err=%v", scope, mode, err)
		}
	}
	loaded, ok, err := db.PassphraseVault(ctx)
	if err != nil || !ok {
		t.Fatalf("vault: found=%v, err=%v", ok, err)
	}
	key, err := keywrap.UnwrapVaultKey("test passphrase", loaded)
	if err != nil {
		t.Fatal(err)
	}
	saved, ok, err := db.AccountKeyWrap(ctx, "alice")
	if err != nil || !ok {
		t.Fatalf("account key: found=%v, err=%v", ok, err)
	}
	if got, err := keywrap.UnwrapAccountKey(key, saved, "alice"); err != nil || !bytes.Equal(got, root) {
		t.Fatalf("account key mismatch: %v", err)
	}
}
