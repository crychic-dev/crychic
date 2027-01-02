// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"maunium.net/go/mautrix/id"

	"crychic/internal/localsecurity"
)

// CipherParams holds live SQLCipher settings observed from an open encrypted
// database alongside Crychic's key-derivation scheme.
type CipherParams struct {
	Active        bool
	Version       string
	Algorithm     string
	PageSize      int
	HMACAlgorithm string
	KDFAlgorithm  string
	KDFIter       int
	KeyDerivation string
}

// DatabaseFileStatus summarizes the on-disk state of one account SQLite file.
type DatabaseFileStatus struct {
	Name      string
	Exists    bool
	Encrypted bool
	SizeBytes int64
}

// AccountLocalSecurity summarizes credential storage and local database
// encryption state for a single account.
type AccountLocalSecurity struct {
	ID                   string
	UserID               id.UserID
	DisplayName          string
	Locked               bool
	CredentialProtection localsecurity.LocalCredentialProtection
	HasLegacyKeyFile     bool
	SecretProfileID      string
	DatabaseMode         localsecurity.DatabaseMode
	Databases            []DatabaseFileStatus
}

// LocalSecurityDetails is the read-only snapshot rendered by the Device Storage
// detail pages.
type LocalSecurityDetails struct {
	Backend                   localsecurity.BackendInfo
	CredentialProtection      localsecurity.LocalCredentialProtection
	PassphraseEnabled         bool
	PassphraseUnlocked        bool
	DatabaseEncryptionEnabled bool
	Migrating                 bool
	HasLockedAccounts         bool
	Cipher                    CipherParams
	Accounts                  []AccountLocalSecurity
}
