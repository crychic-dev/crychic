// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"encoding/json/jsontext"

	"crychic/internal/accountreg"
)

// Storage keeps settings and the account registry between runs. A scope is
// GlobalScope or an account's ID.
type Storage interface {
	// Rows reads the stored values of scope by key.
	Rows(ctx context.Context, scope string) (map[string]jsontext.Value, error)
	// Entries reads the stored map settings of scope by key and entry.
	Entries(ctx context.Context, scope string) (map[string]map[string]jsontext.Value, error)
	// WriteBatch stores changes at once. An empty value deletes its row.
	WriteBatch(ctx context.Context, scope string, rows map[string]jsontext.Value, entries map[string]map[string]jsontext.Value) error
	// Imported reports whether scope no longer reads its older preferences file.
	Imported(ctx context.Context, scope string) (bool, error)
	// Import stores what the older preferences file of scope held.
	Import(ctx context.Context, scope string, rows map[string]jsontext.Value, entries map[string]map[string]jsontext.Value) error

	DatabaseMode(ctx context.Context, scope string) (string, error)
	SetDatabaseMode(ctx context.Context, scope, mode string) error

	AccountRegistry(ctx context.Context) (reg accountreg.Registry, found bool, err error)
	SaveAccountRegistry(ctx context.Context, reg accountreg.Registry) error
}
