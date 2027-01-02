// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package trust

import (
	"context"
	"sync"

	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/uia"
)

// preparedKeys holds the secrets generated for recovery keys that were shown
// to the user and not applied yet, by the key shown.
type preparedKeys struct {
	mu     sync.Mutex
	resets map[string]*EncryptionReset
	keys   map[string]*RecoveryKey
}

// PrepareEncryptionReset generates a new encryption identity and returns the
// recovery key to show the user. Nothing leaves the device until
// ResetEncryption. Call DiscardRecovery when the user gives up.
func (s *Trust) PrepareEncryptionReset() (recoveryKey string, err error) {
	r, err := NewEncryptionReset()
	if err != nil {
		return "", err
	}
	recoveryKey = r.Key.String()
	s.prepared.mu.Lock()
	defer s.prepared.mu.Unlock()
	if s.prepared.resets == nil {
		s.prepared.resets = make(map[string]*EncryptionReset)
	}
	s.prepared.resets[recoveryKey] = r
	return recoveryKey, nil
}

// ResetEncryption replaces the account's encryption identity with the one
// prepared for recoveryKey. When it asks for authentication, call it again with
// the same key: it continues where the last attempt stopped.
func (s *Trust) ResetEncryption(ctx context.Context, recoveryKey string, auth *uia.Auth) error {
	s.prepared.mu.Lock()
	r := s.prepared.resets[recoveryKey]
	s.prepared.mu.Unlock()
	if r == nil {
		return mxerr.ErrClientUnavailable
	}
	if err := s.resetEncryption(ctx, r, auth); err != nil {
		return err
	}
	s.DiscardRecovery(recoveryKey)
	return nil
}

// PrepareRecoveryKey generates a recovery key for ChangeRecoveryKey and returns
// it to show the user.
func (s *Trust) PrepareRecoveryKey() (recoveryKey string, err error) {
	key, err := NewRecoveryKey()
	if err != nil {
		return "", err
	}
	recoveryKey = key.String()
	s.prepared.mu.Lock()
	defer s.prepared.mu.Unlock()
	if s.prepared.keys == nil {
		s.prepared.keys = make(map[string]*RecoveryKey)
	}
	s.prepared.keys[recoveryKey] = key
	return recoveryKey, nil
}

// ChangeRecoveryKey stores this device's secrets under the prepared
// recoveryKey, which replaces the account's recovery key.
func (s *Trust) ChangeRecoveryKey(ctx context.Context, recoveryKey string) error {
	s.prepared.mu.Lock()
	key := s.prepared.keys[recoveryKey]
	s.prepared.mu.Unlock()
	if key == nil {
		return mxerr.ErrClientUnavailable
	}
	if err := s.changeRecoveryKey(ctx, key); err != nil {
		return err
	}
	s.DiscardRecovery(recoveryKey)
	return nil
}

// DiscardRecovery forgets what was prepared for recoveryKey.
func (s *Trust) DiscardRecovery(recoveryKey string) {
	s.prepared.mu.Lock()
	defer s.prepared.mu.Unlock()
	delete(s.prepared.resets, recoveryKey)
	delete(s.prepared.keys, recoveryKey)
}
