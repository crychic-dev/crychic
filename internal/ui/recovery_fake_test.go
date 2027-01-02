// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"fmt"

	"crychic/internal/matrix/uia"
)

// fakeRecovery prepares made-up recovery keys and hands each applied one to
// its callbacks, which may be nil.
type fakeRecovery struct {
	canChange bool
	change    func(key string) error
	reset     func(key string, auth *uia.Auth) error

	prepared  int
	discarded []string
}

func (f *fakeRecovery) prepare() (string, error) {
	f.prepared++
	return fmt.Sprintf("EsT%d abcd efgh ijkm nopq rstu vwxy zABC DEFG HJKL MNPQ RSTU", f.prepared), nil
}

func (f *fakeRecovery) PrepareEncryptionReset() (string, error) { return f.prepare() }
func (f *fakeRecovery) PrepareRecoveryKey() (string, error)     { return f.prepare() }
func (f *fakeRecovery) CanChangeRecoveryKey() bool              { return f.canChange }
func (f *fakeRecovery) DiscardRecovery(key string)              { f.discarded = append(f.discarded, key) }

func (f *fakeRecovery) ResetEncryption(_ context.Context, key string, auth *uia.Auth) error {
	if f.reset == nil {
		return nil
	}
	return f.reset(key, auth)
}

func (f *fakeRecovery) ChangeRecoveryKey(_ context.Context, key string) error {
	if f.change == nil {
		return nil
	}
	return f.change(key)
}
