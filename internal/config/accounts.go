// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"crychic/internal/accountreg"
	"crychic/internal/schemaver"
)

const (
	accountsFile    = "accounts.json"
	accountsDirName = "accounts"
)

// errBothCopies is a name both the old and the new directory have: two copies, which are never merged.
var errBothCopies = errors.New("both directories have files")

func AccountDirs(base Dirs, accountID string) (Dirs, error) {
	if !accountreg.ValidID(accountID) {
		return Dirs{}, fmt.Errorf("invalid account ID %q", accountID)
	}
	subdir := func(root string) string {
		if root == "" {
			return ""
		}
		return filepath.Join(root, accountsDirName, accountID)
	}
	return Dirs{Config: subdir(base.Config), Data: subdir(base.Data), Cache: subdir(base.Cache), Logs: base.Logs}, nil
}

func readLegacyAccountRegistry(configDir string) (accountreg.Registry, bool, error) {
	if configDir == "" {
		return accountreg.Registry{Version: accountreg.Version}, false, nil
	}
	path := filepath.Join(configDir, accountsFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return accountreg.Registry{Version: accountreg.Version}, false, nil
	}
	if err != nil {
		return accountreg.Registry{}, false, err
	}
	var reg accountreg.Registry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return accountreg.Registry{}, false, err
	}
	if reg.Version > accountreg.Version {
		return accountreg.Registry{}, false, &schemaver.DowngradeError{
			Path:         path,
			Table:        "accounts.json",
			Stored:       reg.Version,
			MaxSupported: accountreg.Version,
		}
	}
	reg.Normalize()
	return reg, true, nil
}

func removeLegacyFile(path string, warn func(error)) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) && warn != nil {
		warn(err)
	}
}

// RemoveLegacyPreferences deletes the legacy preferences.json in configDir
// after its settings have been imported into settings.db.
func RemoveLegacyPreferences(configDir string, warn func(error)) {
	if configDir == "" {
		return
	}
	removeLegacyFile(filepath.Join(configDir, prefsFile), warn)
}

// LoadAccountRegistry reads the account registry from db, importing a legacy
// accounts.json from configDir once and removing it after the import commits.
func LoadAccountRegistry(ctx context.Context, db Storage, configDir string, warn func(error)) (accountreg.Registry, bool, error) {
	if db == nil {
		return accountreg.Registry{}, false, errors.New("no settings database")
	}
	reg, found, err := db.AccountRegistry(ctx)
	if err != nil {
		return accountreg.Registry{}, false, err
	}
	if found {
		if configDir != "" {
			removeLegacyFile(filepath.Join(configDir, accountsFile), warn)
		}
		return reg, true, nil
	}
	legacy, legacyFound, err := readLegacyAccountRegistry(configDir)
	if err != nil {
		return accountreg.Registry{}, false, err
	}
	if !legacyFound {
		return accountreg.Registry{Version: accountreg.Version}, false, nil
	}
	if err := db.SaveAccountRegistry(ctx, legacy); err != nil {
		return accountreg.Registry{}, false, err
	}
	removeLegacyFile(filepath.Join(configDir, accountsFile), warn)
	return legacy, true, nil
}

// SaveAccountRegistry persists reg to db.
func SaveAccountRegistry(ctx context.Context, db Storage, reg accountreg.Registry) error {
	if db == nil {
		return errors.New("no settings database")
	}
	return db.SaveAccountRegistry(ctx, reg)
}

func interruptedAccount(data string) (string, error) {
	entries, err := os.ReadDir(filepath.Join(data, accountsDirName))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var id string
	for _, e := range entries {
		if !e.IsDir() || !accountreg.ValidID(e.Name()) {
			continue
		}
		if id != "" {
			return "", fmt.Errorf("multiple account directories in %s without %s", data, accountsFile)
		}
		id = e.Name()
	}
	return id, nil
}

func legacyAccountFiles(root string, names ...string) ([]string, error) {
	var files []string
	for _, name := range names {
		_, err := os.Lstat(filepath.Join(root, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files = append(files, name)
	}
	return files, nil
}

// HasAccountDatabase reports whether dirs still holds the database of any
// account, registered or not.
func HasAccountDatabase(dirs Dirs) (bool, error) {
	for _, f := range []struct{ root, name string }{{dirs.Data, "matrix.db"}, {dirs.Cache, "cache.db"}} {
		if f.root == "" {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(f.root, accountsDirName))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		places := []string{f.root}
		for _, e := range entries {
			if !e.Type().IsRegular() {
				places = append(places, filepath.Join(f.root, accountsDirName, e.Name()))
			}
		}
		for _, place := range places {
			files, err := legacyAccountFiles(place, f.name, f.name+"-wal", f.name+".migrating")
			if err != nil || len(files) > 0 {
				return len(files) > 0, err
			}
		}
	}
	return false, nil
}

func moveAccountFiles(src, dst string, names []string) error {
	// Check the full database set before moving any of its sidecars.
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(dst, name)); err == nil {
			return fmt.Errorf("%w: %s is in both %s and %s", errBothCopies, name, src, dst)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, name := range names {
		if err := os.Rename(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
			return err
		}
	}
	return nil
}

func MigrateSingleAccount(ctx context.Context, db Storage, dirs Dirs, warn func(error)) (accountreg.Registry, bool, error) {
	reg, found, err := LoadAccountRegistry(ctx, db, dirs.Config, warn)
	if err != nil || found || dirs.Data == "" {
		return reg, false, err
	}
	id, err := interruptedAccount(dirs.Data)
	if err != nil {
		return accountreg.Registry{}, false, err
	}
	files, err := legacyAccountFiles(dirs.Data, "matrix.db", "matrix.db-wal", "matrix.db-shm", "sliding_sync.json", "secrets.id", "pickle.key")
	if err != nil {
		return accountreg.Registry{}, false, err
	}
	if id == "" {
		if len(files) == 0 {
			return reg, false, nil
		}
		id, err = accountreg.NewID()
		if err != nil {
			return accountreg.Registry{}, false, err
		}
	}
	acc, err := AccountDirs(dirs, id)
	if err != nil {
		return accountreg.Registry{}, false, err
	}
	for _, dir := range []string{acc.Data, acc.Config} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return accountreg.Registry{}, false, err
		}
	}
	if err := moveAccountFiles(dirs.Data, acc.Data, files); err != nil {
		return accountreg.Registry{}, false, err
	}
	if dirs.Cache != "" {
		migrateAccountCache(dirs.Cache, acc.Cache, warn)
	}
	reg.ActiveAccountID = id
	reg.Accounts = []accountreg.Entry{{ID: id, MigratePrefs: true}}
	if err := SaveAccountRegistry(ctx, db, reg); err != nil {
		return accountreg.Registry{}, false, err
	}
	return reg, true, nil
}

func migrateAccountCache(src, dst string, warn func(error)) {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		if warn != nil {
			warn(err)
		}
		return
	}
	for _, name := range []string{"cache.db", "cache.db-wal", "cache.db-shm", "media"} {
		files, err := legacyAccountFiles(src, name)
		if err == nil {
			err = moveAccountFiles(src, dst, files)
		}
		if err != nil && warn != nil {
			warn(err)
		}
	}
}

func accountRoots(d Dirs) []string {
	var roots []string
	for _, root := range []string{d.Config, d.Data, d.Cache} {
		if root != "" && !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	return roots
}

func CleanupAccountDirs(base Dirs, accountID string) error {
	dirs, err := AccountDirs(base, accountID)
	if err != nil {
		return err
	}
	var errs []error
	for _, dir := range accountRoots(dirs) {
		if err := os.RemoveAll(dir); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func CleanupOrphanAccountDirs(base Dirs, reg accountreg.Registry, warn func(error)) {
	known := make(map[string]bool)
	for _, e := range reg.Accounts {
		if accountreg.ValidID(e.ID) {
			known[e.ID] = true
		}
	}
	for _, root := range accountRoots(base) {
		path := filepath.Join(root, accountsDirName)
		entries, err := os.ReadDir(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) && warn != nil {
				warn(err)
			}
			continue
		}
		for _, entry := range entries {
			if known[entry.Name()] {
				continue
			}
			if err := os.RemoveAll(filepath.Join(path, entry.Name())); err != nil && warn != nil {
				warn(err)
			}
		}
	}
}
