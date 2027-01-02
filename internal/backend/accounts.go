// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
	"database/sql"

	"maunium.net/go/mautrix/id"

	"crychic/internal/localsecurity"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
)

// Accounts owns the sessions of every account on this device.
type Accounts interface {
	AccountCount() int
	ActiveAccountID() string
	ActiveSession() *Session
	ApplyNetworkProxy()
	BeginAddAccount(ctx context.Context) (*Session, error)
	CancelPendingSession(ctx context.Context, pending *Session) error
	ChangePassphrase(ctx context.Context, currentPassphrase string, newPassphrase string) error
	ClearMediaMemoryCaches()
	CommitPendingSession(s *Session) (*Session, error)
	DatabaseEncryptionEnabled() bool
	DatabasePoolStats() map[string]sql.DBStats
	DisablePassphrase(ctx context.Context, passphrase string) error
	EnablePassphrase(ctx context.Context, passphrase string) error
	EnsureLoginSession(ctx context.Context) (*Session, error)
	FlushPending()
	HasAccount(accountID string) bool
	HasLockedAccounts() bool
	HasUserID(userID id.UserID) bool
	IsMigrating() bool
	LocalCredentialProtection() localsecurity.LocalCredentialProtection
	LocalSecurityDetails(ctx context.Context) mxmodel.LocalSecurityDetails
	LogoutAccount(ctx context.Context, accountID string) (string, error)
	MediaMemoryStats() mxmedia.MemoryStats
	PassphraseEnabled() bool
	PassphraseUnlocked() bool
	PendingSession() *Session
	RemoveLockedAccount(ctx context.Context, accountID string) error
	Resumed()
	RetryUnlock(ctx context.Context, accountID string) error
	RetryUnlockAll(ctx context.Context) error
	Session(accountID string) *Session
	Sessions() []*Session
	SetDatabaseEncryption(ctx context.Context, enabled bool) (err error)
	SetNetworkOnline(online bool)
	SetNotificationHandler(v mxmodel.AccountNotificationHandler)
	SetOnActiveChanged(v func(string, string))
	SetOnChange(v func(string))
	SetOnSessionExpired(v func(string, id.UserID))
	SetOnSessionsReloaded(v func())
	Summaries() []mxmodel.AccountSummary
	SwitchAccount(accountID string) (*Session, error)
	TotalBadgeCount() int
	TotalHistoryStats(ctx context.Context) (mxmodel.HistoryUsage, error)
	TotalMediaCacheStats(ctx context.Context) (mxmodel.MediaCacheStats, error)
	UnlockPassphrase(ctx context.Context, passphrase string) error
}
