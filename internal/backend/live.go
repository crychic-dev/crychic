// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
	"crychic/internal/connstate"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/matrix/uia"
	"crychic/internal/state"
)

// Calls is the account's calls, apart from the media of one in progress.
type Calls interface {
	DeclineCall(ctx context.Context, roomID id.RoomID, inviteID id.EventID) error
	MemberDisplayName(roomID id.RoomID, userID id.UserID) string
	RTCSupport() mxmodel.RTCSupport
}

// Connection is how the account reaches its homeserver.
type Connection interface {
	ConnState() (connstate.State, connstate.Problem)
	NetStatus() mxmodel.NetStatus
	// WatchNet measures traffic for NetStatus until stop is called.
	WatchNet() (stop func())
	RetryNow()
	SetNetworkOnline(online bool)
	HomeserverConnectionStatus(rawURL string) mxmodel.HomeserverTLSStatus
}

// Identity is the account's third-party identifiers and identity server.
type Identity interface {
	AcceptIdentityTerms(ctx context.Context, baseURL string, urls []string) error
	AddThreePID(ctx context.Context, v *mxmodel.ThreePIDValidation, auth *uia.Auth) error
	BindThreePID(ctx context.Context, v *mxmodel.ThreePIDValidation, locale string) error
	ConnectIdentityServer(ctx context.Context, rawURL string, locale string) (string, error)
	DeleteThreePID(ctx context.Context, p mxmodel.ThreePID) error
	DisconnectIdentityServer(ctx context.Context) error
	IdentityServerState() state.IdentityServerState
	LookupThreePID(ctx context.Context, medium mxmodel.ThreePIDMedium, address string, locale string) (id.UserID, error)
	LookupThreePIDs(ctx context.Context, items []mxmodel.ThreePID, locale string) (map[mxmodel.ThreePID]id.UserID, error)
	RequestEmailValidation(ctx context.Context, email string) (*mxmodel.ThreePIDValidation, error)
	RequestIdentityEmailValidation(ctx context.Context, email string, locale string) (*mxmodel.ThreePIDValidation, error)
	RequestIdentityPhoneValidation(ctx context.Context, phone string, locale string) (*mxmodel.ThreePIDValidation, error)
	RequestPhoneValidation(ctx context.Context, phone string) (*mxmodel.ThreePIDValidation, error)
	SubmitIdentityPhoneCode(ctx context.Context, v *mxmodel.ThreePIDValidation, code string, locale string) error
	SubmitPhoneCode(ctx context.Context, v *mxmodel.ThreePIDValidation, code string) error
	ThreePIDs(ctx context.Context) ([]mxmodel.ThreePID, error)
	UnbindThreePID(ctx context.Context, p mxmodel.ThreePID) error
}

// Presence is who is online and typing.
type Presence interface {
	FetchUser(ctx context.Context, userID id.UserID)
	SetIdle(idle bool)
	SetStatusMessage(ctx context.Context, msg string) error
	SetTypingSource(ctx context.Context, roomID id.RoomID, source mxmodel.TypingSource, typing bool)
}

// RoomState is room state kept in memory.
type RoomState interface {
	BotCommands(roomID id.RoomID) []mxmodel.BotCommand
	KnockCount(roomID id.RoomID) int
	ThirdPartyInviteCount(roomID id.RoomID) int
	ThirdPartyInvites(ctx context.Context, roomID id.RoomID) []mxmodel.ThirdPartyInvite
}
