// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package custody

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"crychic/internal/config"
	"crychic/internal/config/settingsdb"
	"crychic/internal/localsecurity"
)

func PendingStartupMigration(ctx context.Context, db *settingsdb.DB) localsecurity.DatabaseMode {
	mode, _ := db.PendingDatabaseMigration(ctx)
	return localsecurity.DatabaseMode(mode)
}

func detectDiskDatabaseMode(dirs config.Dirs) (localsecurity.DatabaseMode, bool, error) {
	matrix, err := EncryptedHeader(filepath.Join(dirs.Data, "matrix.db"))
	if err != nil {
		return "", false, err
	}
	cache, err := EncryptedHeader(filepath.Join(dirs.Cache, "cache.db"))
	if errors.Is(err, os.ErrNotExist) {
		cache = matrix
	} else if err != nil || matrix != cache {
		return "", false, err
	}
	if matrix {
		return localsecurity.DatabaseEncrypted, true, nil
	}
	return localsecurity.DatabasePlain, true, nil
}
