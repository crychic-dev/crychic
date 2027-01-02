// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/uia"
)

// Trust is device verification, encryption keys and their recovery.
type Trust interface {
	AcceptVerification(ctx context.Context) error
	CanAnswerRequest(eventID id.EventID) bool
	CanChangeRecoveryKey() bool
	CancelVerification(ctx context.Context, mismatch bool) error
	ChangeRecoveryKey(ctx context.Context, recoveryKey string) error
	ConfirmQRScan(ctx context.Context) error
	ConfirmVerification(ctx context.Context) error
	DiscardRecovery(recoveryKey string)
	DismissVerification()
	ExportRoomKeys(ctx context.Context, passphrase string) ([]byte, error)
	ImportRoomKeys(ctx context.Context, passphrase string, data []byte) (imported int, total int, err error)
	OpenRequest(ctx context.Context, eventID id.EventID) error
	PrepareEncryptionReset() (recoveryKey string, err error)
	PrepareRecoveryKey() (recoveryKey string, err error)
	RerequestSession(ctx context.Context, roomID id.RoomID, sessionID id.SessionID, sender id.UserID) error
	ResetEncryption(ctx context.Context, recoveryKey string, auth *uia.Auth) error
	ScanQRCode(ctx context.Context, data []byte) error
	StartEmojiVerification(ctx context.Context) error
	StartSelfVerification(ctx context.Context) error
}
