// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

// People is other users: their profiles, trust, direct chats and moderation of
// their accounts.
type People interface {
	AdminWhois(ctx context.Context, userID id.UserID) (sessions []mxmodel.WhoisSession, ok bool, err error)
	CachedMutualRooms(userID id.UserID) (*mxmodel.MutualRoomsResult, bool)
	CachedUserProfile(userID id.UserID, roomID id.RoomID) (mxmodel.UserProfile, bool)
	EnsureNFCDM(ctx context.Context, peerUserID id.UserID, initiate bool) error
	GetAccountModeration(ctx context.Context, userID id.UserID) (status mxmodel.AccountModeration, ok bool, err error)
	GetMutualRooms(ctx context.Context, userID id.UserID) (*mxmodel.MutualRoomsResult, error)
	GetUserBanner(ctx context.Context, userID id.UserID) (id.ContentURIString, error)
	GetUserDetails(ctx context.Context, userID id.UserID, roomID id.RoomID) *mxmodel.UserDetails
	GetUserEncryptionInfo(ctx context.Context, userID id.UserID) (*mxmodel.UserEncryptionInfo, error)
	GetUserProfile(ctx context.Context, userID id.UserID, roomID id.RoomID) (mxmodel.UserProfile, error)
	GetUserProperties(ctx context.Context, userID id.UserID) (string, error)
	IgnoreUser(ctx context.Context, userID id.UserID) error
	KnownUserBanner(userID id.UserID) (id.ContentURIString, bool)
	LookupUser(ctx context.Context, userID id.UserID) (mxmodel.DirectoryUser, error)
	NFCLocalIdentity(ctx context.Context) (mxmodel.NFCLocalCard, error)
	OpenOrCreateDM(ctx context.Context, userID id.UserID) (id.RoomID, error)
	ReportUser(ctx context.Context, userID id.UserID, reason string) error
	ResetUserMasterKeyTOFU(ctx context.Context, userID id.UserID, masterKey string) (*mxmodel.UserEncryptionInfo, error)
	SearchDirectoryPage(ctx context.Context, query string, servers []string, network mxmodel.DirectoryNetworkFilter, previous mxmodel.DirectoryPage) (mxmodel.DirectoryPage, error)
	SearchDirectoryUsers(ctx context.Context, query string) ([]mxmodel.DirectoryUser, error)
	SetAccountLocked(ctx context.Context, userID id.UserID, locked bool) error
	SetAccountSuspended(ctx context.Context, userID id.UserID, suspended bool) error
	UnignoreUser(ctx context.Context, userID id.UserID) error
	VerificationPeerName(v state.Verification) string
	VerifyUser(ctx context.Context, userID id.UserID) error
	VerifyUserByNFC(ctx context.Context, peerUserID id.UserID, peerDeviceID id.DeviceID, peerDeviceKey [32]byte, peerMasterKey [32]byte) error
}
