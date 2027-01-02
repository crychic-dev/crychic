// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/mxrich"
	"crychic/internal/state"
)

// Rooms is rooms and spaces: joining, members, settings and permissions.
type Rooms interface {
	AcceptInvite(ctx context.Context, roomID id.RoomID) error
	AcceptKnock(ctx context.Context, roomID id.RoomID, userID id.UserID) (mxmodel.InviteHistoryNotice, error)
	ActiveSpace() id.RoomID
	AddRoomAlias(ctx context.Context, roomID id.RoomID, alias id.RoomAlias, setCanonical bool) error
	AddSpaceChild(ctx context.Context, spaceID id.RoomID, childID id.RoomID, admitMembers bool) error
	BanUserWithOptions(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error
	CanEditSpaceChildren(ctx context.Context, spaceID id.RoomID) bool
	CanRevokeSpaceMembers(ctx context.Context, roomID id.RoomID, spaceID id.RoomID) bool
	CanSendMessages(ctx context.Context, roomID id.RoomID) bool
	ClearOwnRoomAvatar(ctx context.Context, roomID id.RoomID) error
	ClearRoomAvatar(ctx context.Context, roomID id.RoomID) error
	ClearRoomBanner(ctx context.Context, roomID id.RoomID) error
	CreateRoom(ctx context.Context, options mxmodel.CreateRoomOptions) (id.RoomID, error)
	DenyKnock(ctx context.Context, roomID id.RoomID, userID id.UserID) error
	EnsureRoomLoaded(ctx context.Context, roomID id.RoomID)
	EnsureSpaceHierarchy(spaceID id.RoomID)
	ForgetRoom(ctx context.Context, rid id.RoomID) error
	GetBannedMembers(ctx context.Context, roomID id.RoomID) []mxmodel.BannedMember
	GetKnockRequests(ctx context.Context, roomID id.RoomID) []mxmodel.KnockRequest
	GetMemberPowerLevel(ctx context.Context, roomID id.RoomID, userID id.UserID) int
	GetOwnRoomProfile(ctx context.Context, roomID id.RoomID) mxmodel.OwnRoomProfile
	GetRoomDetails(ctx context.Context, roomID id.RoomID) *mxmodel.RoomDetails
	GetRoomDirectoryVisibility(ctx context.Context, roomID id.RoomID) (bool, error)
	GetRoomGuestAccess(ctx context.Context, roomID id.RoomID) event.GuestAccess
	GetRoomJoinRuleRaw(ctx context.Context, roomID id.RoomID) event.JoinRule
	GetRoomModerationCaps(ctx context.Context, roomID id.RoomID) mxmodel.RoomModerationCaps
	GetRoomPowerLevels(ctx context.Context, roomID id.RoomID) mxmodel.RoomPowerLevelsSnapshot
	GetRoomSettingsCaps(ctx context.Context, roomID id.RoomID) mxmodel.RoomSettingsCaps
	GetRoomSource(ctx context.Context, roomID id.RoomID) (*mxmodel.RoomSource, error)
	GetRoomSummary(ctx context.Context, roomIDOrAlias string, via []string) (*state.SpaceChildRoom, error)
	InviteTarget(ctx context.Context, roomID id.RoomID, target string, locale string) (mxmodel.InviteHistoryNotice, error)
	IsMemberMuted(ctx context.Context, roomID id.RoomID, userID id.UserID) bool
	IsRoomCreator(ctx context.Context, roomID id.RoomID, userID id.UserID) bool
	IsRoomReplaced(ctx context.Context, roomID id.RoomID) bool
	JoinRoom(ctx context.Context, roomIDOrAlias string, via []string) (id.RoomID, error)
	KickUserWithOptions(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error
	KnockRoom(ctx context.Context, roomIDOrAlias string, via []string, reason string) (id.RoomID, error)
	LeaveAndForgetRoom(ctx context.Context, rid id.RoomID) error
	LeaveRoom(ctx context.Context, roomID id.RoomID) error
	MarkSpaceRead(ctx context.Context, spaceID id.RoomID) (mxmodel.SpaceReadResult, error)
	MoveSpaceChild(ctx context.Context, spaceID id.RoomID, childID id.RoomID, delta int) error
	MuteMember(ctx context.Context, roomID id.RoomID, userID id.UserID) error
	PreviewRoomEventContext(ctx context.Context, roomID id.RoomID, eventID id.EventID) (*mxmodel.HistoryPreview, error)
	PreviewRoomHistory(ctx context.Context, roomID id.RoomID, from string) (*mxmodel.HistoryPreview, error)
	RejectInvite(ctx context.Context, roomID id.RoomID) error
	RejectInviteAndIgnoreInviter(ctx context.Context, roomID id.RoomID) error
	RemoveRoomAlias(ctx context.Context, roomID id.RoomID, alias id.RoomAlias) error
	RemoveRoomPolicyServer(ctx context.Context, roomID id.RoomID) error
	RemoveSpaceChild(ctx context.Context, spaceID id.RoomID, childID id.RoomID, revokeMembers bool) error
	ReorderTopLevelSpace(ctx context.Context, spaceID id.RoomID, toIndex int) error
	ReportRoom(ctx context.Context, roomID id.RoomID, reason string) error
	ResetOwnRoomProfile(ctx context.Context, roomID id.RoomID) (mxmodel.OwnRoomProfile, error)
	RevokeThirdPartyInvite(ctx context.Context, roomID id.RoomID, token string) error
	RoomHistorySharing(roomID id.RoomID) mxmodel.HistorySharing
	RoomJoinRule(roomID id.RoomID) event.JoinRule
	RoomLink(roomID id.RoomID) string
	RoomListProgress() (loaded int, total int, loading bool)
	RoomMembership(roomID id.RoomID, userID id.UserID) event.Membership
	SetActiveSpace(spaceID id.RoomID)
	SetMemberPowerLevel(ctx context.Context, roomID id.RoomID, userID id.UserID, level int) error
	SetOwnRoomAvatar(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string) (id.ContentURIString, error)
	SetOwnRoomDisplayName(ctx context.Context, roomID id.RoomID, displayName string) error
	SetRoomAvatar(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string) error
	SetRoomBanner(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string) (id.ContentURIString, error)
	SetRoomCanonicalAlias(ctx context.Context, roomID id.RoomID, alias id.RoomAlias) error
	SetRoomDirectoryVisibility(ctx context.Context, roomID id.RoomID, public bool) error
	SetRoomFavourite(ctx context.Context, roomID id.RoomID, fav bool) error
	SetRoomGuestAccess(ctx context.Context, roomID id.RoomID, access event.GuestAccess) error
	SetRoomJoinRule(ctx context.Context, roomID id.RoomID, rule event.JoinRule) error
	SetRoomLowPriority(ctx context.Context, roomID id.RoomID, low bool) error
	SetRoomMarkedUnread(ctx context.Context, roomID id.RoomID, unread bool) error
	SetRoomName(ctx context.Context, roomID id.RoomID, name string) error
	SetRoomNotifyLevel(ctx context.Context, roomID id.RoomID, level state.RoomNotifyLevel) error
	SetRoomPolicyServer(ctx context.Context, roomID id.RoomID, server string) (mxmodel.RoomPolicyServer, error)
	SetRoomTag(ctx context.Context, roomID id.RoomID, tag event.RoomTag, on bool) error
	SetRoomTopic(ctx context.Context, roomID id.RoomID, topic mxrich.Draft) error
	UnbanUser(ctx context.Context, roomID id.RoomID, userID id.UserID) error
	UnmuteMember(ctx context.Context, roomID id.RoomID, userID id.UserID) error
	UpdateRoomPowerLevels(ctx context.Context, roomID id.RoomID, patch mxmodel.RoomPowerLevelsPatch) error
	UpgradeRoomVersion(ctx context.Context, roomID id.RoomID, newVersion id.RoomVersion) (id.RoomID, error)
	WithdrawKnock(ctx context.Context, roomID id.RoomID) error
}
