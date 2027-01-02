// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"os"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/connstate"
	"crychic/internal/matrix"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/matrix/uia"
	"crychic/internal/mxrich"
	"crychic/internal/state"
	"crychic/internal/ui/login"
	"crychic/internal/voicemsg"
)

// serviceFake is a backend.Service whose answers a test chooses: one method
// through its Fn field, or the methods of a smaller interface through an API
// field. Everything else goes to the service it wraps. Set the fields before
// anything calls the method.
type serviceFake struct {
	backend.Service
	CreateRoomFn                   func(ctx context.Context, options mxmodel.CreateRoomOptions) (id.RoomID, error)
	CanEditSpaceChildrenFn         func(ctx context.Context, spaceID id.RoomID) bool
	AddSpaceChildFn                func(ctx context.Context, spaceID id.RoomID, childID id.RoomID, admitMembers bool) error
	RemoveSpaceChildFn             func(ctx context.Context, spaceID id.RoomID, childID id.RoomID, revokeMembers bool) error
	CanRevokeSpaceMembersFn        func(ctx context.Context, roomID id.RoomID, spaceID id.RoomID) bool
	MoveSpaceChildFn               func(ctx context.Context, spaceID id.RoomID, childID id.RoomID, delta int) error
	MarkSpaceReadFn                func(ctx context.Context, spaceID id.RoomID) (mxmodel.SpaceReadResult, error)
	SetRoomNotifyLevelFn           func(ctx context.Context, roomID id.RoomID, level state.RoomNotifyLevel) error
	GetRoomSummaryFn               func(ctx context.Context, roomIDOrAlias string, via []string) (*state.SpaceChildRoom, error)
	RoomJoinRuleFn                 func(roomID id.RoomID) event.JoinRule
	LeaveRoomFn                    func(ctx context.Context, roomID id.RoomID) error
	LeaveAndForgetRoomFn           func(ctx context.Context, rid id.RoomID) error
	ForgetRoomFn                   func(ctx context.Context, rid id.RoomID) error
	JoinRoomFn                     func(ctx context.Context, roomIDOrAlias string, via []string) (id.RoomID, error)
	GetRoomSourceFn                func(ctx context.Context, roomID id.RoomID) (*mxmodel.RoomSource, error)
	GetRoomAccountDataSourceFn     func(ctx context.Context, roomID id.RoomID) (*mxmodel.AccountDataSource, error)
	ReorderTopLevelSpaceFn         func(ctx context.Context, spaceID id.RoomID, toIndex int) error
	InviteTargetFn                 func(ctx context.Context, roomID id.RoomID, target string, locale string) (mxmodel.InviteHistoryNotice, error)
	RoomHistorySharingFn           func(roomID id.RoomID) mxmodel.HistorySharing
	AcceptInviteFn                 func(ctx context.Context, roomID id.RoomID) error
	RejectInviteFn                 func(ctx context.Context, roomID id.RoomID) error
	RejectInviteAndIgnoreInviterFn func(ctx context.Context, roomID id.RoomID) error
	SetBlockInvitesFn              func(ctx context.Context, block bool) error
	IgnoreUserFn                   func(ctx context.Context, userID id.UserID) error
	UnignoreUserFn                 func(ctx context.Context, userID id.UserID) error
	GetMutualRoomsFn               func(ctx context.Context, userID id.UserID) (*mxmodel.MutualRoomsResult, error)
	AdminWhoisFn                   func(ctx context.Context, userID id.UserID) ([]mxmodel.WhoisSession, bool, error)
	GetUserProfileFn               func(ctx context.Context, userID id.UserID, roomID id.RoomID) (mxmodel.UserProfile, error)
	GetUserPropertiesFn            func(ctx context.Context, userID id.UserID) (string, error)
	KickUserWithOptionsFn          func(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error
	BanUserWithOptionsFn           func(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error
	ReloadTimelineFn               func(ctx context.Context, roomID id.RoomID, paneID string) error
	GetReactionDetailsFn           func(ctx context.Context, roomID id.RoomID, eventID id.EventID, key string) mxmodel.ReactionDetails
	GetStickerEventDetailsFn       func(ctx context.Context, roomID id.RoomID, eventID id.EventID, mxc id.ContentURIString) mxmodel.ReactionDetails
	PinMessageFn                   func(ctx context.Context, roomID id.RoomID, paneID string, eventID id.EventID) error
	UnpinMessageFn                 func(ctx context.Context, roomID id.RoomID, paneID string, eventID id.EventID) error
	PreviewRoomHistoryFn           func(ctx context.Context, roomID id.RoomID, from string) (*mxmodel.HistoryPreview, error)
	PreviewRoomEventContextFn      func(ctx context.Context, roomID id.RoomID, eventID id.EventID) (*mxmodel.HistoryPreview, error)
	JumpToDateFn                   func(ctx context.Context, roomID id.RoomID, paneID string, day time.Time) (id.EventID, error)
	CanSendMessagesFn              func(ctx context.Context, roomID id.RoomID) bool
	SendPollFn                     func(ctx context.Context, roomID id.RoomID, draft mxmodel.PollDraft, rel mxmodel.Relation) error
	CanSendEventFn                 func(ctx context.Context, roomID id.RoomID, evtType string) bool
	ScheduleTextFn                 func(ctx context.Context, roomID id.RoomID, draft mxrich.Draft, rel mxmodel.Relation, formatted bool, previews []*event.BeeperLinkPreview, sendAt time.Time) error
	SendScheduledNowFn             func(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error
	CancelScheduledFn              func(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error
	DismissScheduledFn             func(ctx context.Context, roomID id.RoomID, delayID id.DelayID)
	ForwardMessagesFn              func(ctx context.Context, to id.RoomID, from id.RoomID, events []id.EventID) error
	UploadMediaFn                  func(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string, onProgress func(mxmedia.UploadProgress)) (*mxmedia.UploadedMedia, error)
	SendMediaFn                    func(ctx context.Context, roomID id.RoomID, media *mxmedia.UploadedMedia, caption mxrich.Draft, formatted bool, rel mxmodel.Relation) error
	ServerCapabilitiesFn           func() mxmodel.ServerCapabilities
	FetchServerInfoFn              func(ctx context.Context) (mxmodel.ServerInfo, error)
	FetchRemoteServerInfoFn        func(ctx context.Context, serverName string) (mxmodel.ServerInfo, error)
	GetCustomEmojiPacksFn          func(ctx context.Context, roomID id.RoomID) []state.CustomEmojiPack
	GetStickerPacksFn              func(ctx context.Context, roomID id.RoomID) []state.CustomEmojiPack
	GetAccountDataSourceFn         func(ctx context.Context) (*mxmodel.AccountDataSource, error)
	GetOwnTimeZoneFn               func(ctx context.Context) (string, error)
	SetOwnTimeZoneFn               func(ctx context.Context, tz string) error
	SetOwnBioFn                    func(ctx context.Context, bio mxrich.Draft) error
	SetOwnPronounsFn               func(ctx context.Context, summary string) error
	AccessTokenFn                  func() string
	AccountManagementFn            func(ctx context.Context) (*mxmodel.AccountManagement, error)
	UpgradeGuestFn                 func(ctx context.Context, req mxmodel.RegisterRequest) error
	ChangePasswordFn               func(ctx context.Context, newPassword string, logoutDevices bool, auth *uia.Auth) error
	GenerateLoginTokenFn           func(ctx context.Context, auth *uia.Auth) (mxmodel.LoginToken, error)
	DeactivateAccountFn            func(ctx context.Context, erase bool, auth *uia.Auth) error
	LogoutAllFn                    func(ctx context.Context) error
	GetUserEncryptionInfoFn        func(ctx context.Context, userID id.UserID) (*mxmodel.UserEncryptionInfo, error)
	ResetUserMasterKeyTOFUFn       func(ctx context.Context, userID id.UserID, masterKey string) (*mxmodel.UserEncryptionInfo, error)
	GetOwnDevicesFn                func(ctx context.Context) ([]mxmodel.OwnDeviceInfo, error)
	RenameOwnDeviceFn              func(ctx context.Context, deviceID id.DeviceID, name string) error
	DeleteOwnDevicesFn             func(ctx context.Context, deviceIDs []id.DeviceID, auth *uia.Auth) error
	GetRoomPowerLevelsFn           func(ctx context.Context, roomID id.RoomID) mxmodel.RoomPowerLevelsSnapshot
	UpdateRoomPowerLevelsFn        func(ctx context.Context, roomID id.RoomID, patch mxmodel.RoomPowerLevelsPatch) error
	SetRoomNameFn                  func(ctx context.Context, roomID id.RoomID, name string) error
	SetRoomTopicFn                 func(ctx context.Context, roomID id.RoomID, topic mxrich.Draft) error
	SetRoomBannerFn                func(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string) (id.ContentURIString, error)
	ClearRoomBannerFn              func(ctx context.Context, roomID id.RoomID) error
	SetRoomJoinRuleFn              func(ctx context.Context, roomID id.RoomID, rule event.JoinRule) error
	SetRoomPolicyServerFn          func(ctx context.Context, roomID id.RoomID, server string) (mxmodel.RoomPolicyServer, error)
	RemoveRoomPolicyServerFn       func(ctx context.Context, roomID id.RoomID) error
	SetRoomGuestAccessFn           func(ctx context.Context, roomID id.RoomID, access event.GuestAccess) error
	UpgradeRoomVersionFn           func(ctx context.Context, roomID id.RoomID, newVersion id.RoomVersion) (id.RoomID, error)
	GetOwnRoomProfileFn            func(ctx context.Context, roomID id.RoomID) mxmodel.OwnRoomProfile
	SetOwnRoomDisplayNameFn        func(ctx context.Context, roomID id.RoomID, displayName string) error
	SetOwnRoomAvatarFn             func(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string) (id.ContentURIString, error)
	ClearOwnRoomAvatarFn           func(ctx context.Context, roomID id.RoomID) error
	ResetOwnRoomProfileFn          func(ctx context.Context, roomID id.RoomID) (mxmodel.OwnRoomProfile, error)
	RefreshOwnAccountProfileFn     func(ctx context.Context) (mxmodel.OwnRoomProfile, error)
	GetKnockRequestsFn             func(ctx context.Context, roomID id.RoomID) []mxmodel.KnockRequest
	AcceptKnockFn                  func(ctx context.Context, roomID id.RoomID, userID id.UserID) (mxmodel.InviteHistoryNotice, error)
	DenyKnockFn                    func(ctx context.Context, roomID id.RoomID, userID id.UserID) error
	GetRoomModerationCapsFn        func(ctx context.Context, roomID id.RoomID) mxmodel.RoomModerationCaps
	RevokeThirdPartyInviteFn       func(ctx context.Context, roomID id.RoomID, token string) error
	SetRoomMarkedUnreadFn          func(ctx context.Context, roomID id.RoomID, unread bool) error
	OpenTimelineFn                 func(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult
	WarmRoomBackgroundFn           func(ctx context.Context, roomID id.RoomID)
	RerequestSessionFn             func(ctx context.Context, roomID id.RoomID, sessionID id.SessionID, sender id.UserID) error
	StartSelfVerificationFn        func(ctx context.Context) error
	RTCSupportFn                   func() mxmodel.RTCSupport
	BotCommandsFn                  func(roomID id.RoomID) []mxmodel.BotCommand
	KnockCountFn                   func(roomID id.RoomID) int
	ThirdPartyInvitesFn            func(ctx context.Context, roomID id.RoomID) []mxmodel.ThirdPartyInvite
	ThirdPartyInviteCountFn        func(roomID id.RoomID) int
	MediaFileFn                    func(ctx context.Context, ref mxmedia.FileRef, onProgress func(downloaded int64, total int64)) (string, error)
	FetchBoundedBytesFn            func(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo, maxBytes int64) ([]byte, error)

	LoginAPI        login.AuthService
	ReloginAPI      reloginService
	ComposerAPI     composerSender
	VoiceAPI        voiceSender
	URLPreviewAPI   urlPreviewService
	MediaPreviewAPI mediaPreviewPolicy
	ModerationAPI   accountModerationBackend
	EmailAPI        emailNotifyBackend
	ThreePIDAPI     threePIDBackend
	IdentityAPI     identityServerBackend
	DiscoveryAPI    identityDiscoveryBackend
	RecoveryAPI     recoveryBackend
	ConnAPI         connService

	// MediaFn replaces the whole media manager.
	MediaFn func() backend.Media

	trust     *trustFake
	calls     *callsFake
	roomState *roomStateFake
	media     *mediaFake
	identity  *identityFake
	conn      *connectionFake
}

// serviceFor returns the fake behind a, putting one in front of its service, or
// of an offlineService when it has none. The store then holds all there is, so
// the rooms in it open without loading.
func serviceFor(a *App) *serviceFake {
	if a.matrix == nil && a.store != nil {
		a.store.WithLock(func(st *state.Store) {
			for _, room := range st.Rooms {
				room.TimelineHydrated = true
			}
		})
	}
	return loadingServiceFor(a)
}

// loadingServiceFor is serviceFor for a test about loading a room's timeline.
func loadingServiceFor(a *App) *serviceFake {
	if f, ok := a.matrix.(*serviceFake); ok {
		return f
	}
	base := a.matrix
	if base == nil {
		base = offlineService{matrix.NewLocalService(a.store).Backend()}
	}
	f := newServiceFake(base)
	a.matrix = f
	return f
}

// sessionServiceFor is serviceFor for an account that is not shown yet.
func sessionServiceFor(sess *backend.Session) *serviceFake {
	f, ok := sess.Service.(*serviceFake)
	if !ok {
		f = newServiceFake(sess.Service)
		sess.Service = f
	}
	return f
}

func newServiceFake(base backend.Service) *serviceFake {
	f := &serviceFake{Service: base}
	f.trust = &trustFake{base.Trust(), f}
	f.calls = &callsFake{base.Calls(), f}
	f.roomState = &roomStateFake{base.RoomState(), f}
	f.media = &mediaFake{base.Media(), f}
	f.identity = &identityFake{base.Identity(), f}
	f.conn = &connectionFake{base.Conn(), f}
	return f
}

func (f *serviceFake) Trust() backend.Trust         { return f.trust }
func (f *serviceFake) Calls() backend.Calls         { return f.calls }
func (f *serviceFake) RoomState() backend.RoomState { return f.roomState }
func (f *serviceFake) Identity() backend.Identity   { return f.identity }
func (f *serviceFake) Conn() backend.Connection     { return f.conn }

func (f *serviceFake) Media() backend.Media {
	switch {
	case f.MediaFn != nil:
		return f.MediaFn()
	case f.media.Media == nil && f.MediaFileFn == nil && f.FetchBoundedBytesFn == nil:
		return nil
	}
	return f.media
}

type (
	trustFake struct {
		backend.Trust
		f *serviceFake
	}
	callsFake struct {
		backend.Calls
		f *serviceFake
	}
	roomStateFake struct {
		backend.RoomState
		f *serviceFake
	}
	mediaFake struct {
		backend.Media
		f *serviceFake
	}
	identityFake struct {
		backend.Identity
		f *serviceFake
	}
	connectionFake struct {
		backend.Connection
		f *serviceFake
	}
)

func (x *serviceFake) AcceptInvite(ctx context.Context, roomID id.RoomID) error {
	if x.AcceptInviteFn != nil {
		return x.AcceptInviteFn(ctx, roomID)
	}
	return x.Service.AcceptInvite(ctx, roomID)
}

func (x *serviceFake) AcceptKnock(ctx context.Context, roomID id.RoomID, userID id.UserID) (mxmodel.InviteHistoryNotice, error) {
	if x.AcceptKnockFn != nil {
		return x.AcceptKnockFn(ctx, roomID, userID)
	}
	return x.Service.AcceptKnock(ctx, roomID, userID)
}

func (x *serviceFake) AccessToken() string {
	if x.AccessTokenFn != nil {
		return x.AccessTokenFn()
	}
	return x.Service.AccessToken()
}

func (x *serviceFake) AccountManagement(ctx context.Context) (*mxmodel.AccountManagement, error) {
	if x.AccountManagementFn != nil {
		return x.AccountManagementFn(ctx)
	}
	return x.Service.AccountManagement(ctx)
}

func (x *serviceFake) AddSpaceChild(ctx context.Context, spaceID id.RoomID, childID id.RoomID, admitMembers bool) error {
	if x.AddSpaceChildFn != nil {
		return x.AddSpaceChildFn(ctx, spaceID, childID, admitMembers)
	}
	return x.Service.AddSpaceChild(ctx, spaceID, childID, admitMembers)
}

func (x *serviceFake) AdminWhois(ctx context.Context, userID id.UserID) ([]mxmodel.WhoisSession, bool, error) {
	if x.AdminWhoisFn != nil {
		return x.AdminWhoisFn(ctx, userID)
	}
	return x.Service.AdminWhois(ctx, userID)
}

func (x *serviceFake) BanUserWithOptions(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error {
	if x.BanUserWithOptionsFn != nil {
		return x.BanUserWithOptionsFn(ctx, roomID, userID, reason, redactEvents)
	}
	return x.Service.BanUserWithOptions(ctx, roomID, userID, reason, redactEvents)
}

func (x *serviceFake) CanEditSpaceChildren(ctx context.Context, spaceID id.RoomID) bool {
	if x.CanEditSpaceChildrenFn != nil {
		return x.CanEditSpaceChildrenFn(ctx, spaceID)
	}
	return x.Service.CanEditSpaceChildren(ctx, spaceID)
}

func (x *serviceFake) CanRevokeSpaceMembers(ctx context.Context, roomID id.RoomID, spaceID id.RoomID) bool {
	if x.CanRevokeSpaceMembersFn != nil {
		return x.CanRevokeSpaceMembersFn(ctx, roomID, spaceID)
	}
	return x.Service.CanRevokeSpaceMembers(ctx, roomID, spaceID)
}

func (x *serviceFake) CanSendEvent(ctx context.Context, roomID id.RoomID, evtType string) bool {
	if x.CanSendEventFn != nil {
		return x.CanSendEventFn(ctx, roomID, evtType)
	}
	return x.Service.CanSendEvent(ctx, roomID, evtType)
}

func (x *serviceFake) CanSendMessages(ctx context.Context, roomID id.RoomID) bool {
	if x.CanSendMessagesFn != nil {
		return x.CanSendMessagesFn(ctx, roomID)
	}
	return x.Service.CanSendMessages(ctx, roomID)
}

func (x *serviceFake) CancelScheduled(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error {
	if x.CancelScheduledFn != nil {
		return x.CancelScheduledFn(ctx, roomID, delayID)
	}
	return x.Service.CancelScheduled(ctx, roomID, delayID)
}

func (x *serviceFake) ChangePassword(ctx context.Context, newPassword string, logoutDevices bool, auth *uia.Auth) error {
	if x.ChangePasswordFn != nil {
		return x.ChangePasswordFn(ctx, newPassword, logoutDevices, auth)
	}
	return x.Service.ChangePassword(ctx, newPassword, logoutDevices, auth)
}

func (x *serviceFake) CheckUsernameAvailable(ctx context.Context, homeserverURL string, username string) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.CheckUsernameAvailable(ctx, homeserverURL, username)
	}
	return x.Service.CheckUsernameAvailable(ctx, homeserverURL, username)
}

func (x *serviceFake) ClearOwnRoomAvatar(ctx context.Context, roomID id.RoomID) error {
	if x.ClearOwnRoomAvatarFn != nil {
		return x.ClearOwnRoomAvatarFn(ctx, roomID)
	}
	return x.Service.ClearOwnRoomAvatar(ctx, roomID)
}

func (x *serviceFake) ClearRoomBanner(ctx context.Context, roomID id.RoomID) error {
	if x.ClearRoomBannerFn != nil {
		return x.ClearRoomBannerFn(ctx, roomID)
	}
	return x.Service.ClearRoomBanner(ctx, roomID)
}

func (x *serviceFake) CreateRoom(ctx context.Context, options mxmodel.CreateRoomOptions) (id.RoomID, error) {
	if x.CreateRoomFn != nil {
		return x.CreateRoomFn(ctx, options)
	}
	return x.Service.CreateRoom(ctx, options)
}

func (x *serviceFake) CreateVoiceFile() (*os.File, error) {
	if x.VoiceAPI != nil {
		return x.VoiceAPI.CreateVoiceFile()
	}
	return x.Service.CreateVoiceFile()
}

func (x *serviceFake) DeactivateAccount(ctx context.Context, erase bool, auth *uia.Auth) error {
	if x.DeactivateAccountFn != nil {
		return x.DeactivateAccountFn(ctx, erase, auth)
	}
	return x.Service.DeactivateAccount(ctx, erase, auth)
}

func (x *serviceFake) DeleteOwnDevices(ctx context.Context, deviceIDs []id.DeviceID, auth *uia.Auth) error {
	if x.DeleteOwnDevicesFn != nil {
		return x.DeleteOwnDevicesFn(ctx, deviceIDs, auth)
	}
	return x.Service.DeleteOwnDevices(ctx, deviceIDs, auth)
}

func (x *serviceFake) DenyKnock(ctx context.Context, roomID id.RoomID, userID id.UserID) error {
	if x.DenyKnockFn != nil {
		return x.DenyKnockFn(ctx, roomID, userID)
	}
	return x.Service.DenyKnock(ctx, roomID, userID)
}

func (x *serviceFake) DiscoverAndGetFlows(ctx context.Context, raw string) (*mxmodel.LoginInfo, error) {
	if x.LoginAPI != nil {
		return x.LoginAPI.DiscoverAndGetFlows(ctx, raw)
	}
	return x.Service.DiscoverAndGetFlows(ctx, raw)
}

func (x *serviceFake) DismissScheduled(ctx context.Context, roomID id.RoomID, delayID id.DelayID) {
	if x.DismissScheduledFn != nil {
		x.DismissScheduledFn(ctx, roomID, delayID)
		return
	}
	x.Service.DismissScheduled(ctx, roomID, delayID)
}

func (x *serviceFake) EmailNotificationAddresses(ctx context.Context) ([]string, error) {
	if x.EmailAPI != nil {
		return x.EmailAPI.EmailNotificationAddresses(ctx)
	}
	return x.Service.EmailNotificationAddresses(ctx)
}

func (x *serviceFake) FetchRemoteServerInfo(ctx context.Context, serverName string) (mxmodel.ServerInfo, error) {
	if x.FetchRemoteServerInfoFn != nil {
		return x.FetchRemoteServerInfoFn(ctx, serverName)
	}
	return x.Service.FetchRemoteServerInfo(ctx, serverName)
}

func (x *serviceFake) FetchServerInfo(ctx context.Context) (mxmodel.ServerInfo, error) {
	if x.FetchServerInfoFn != nil {
		return x.FetchServerInfoFn(ctx)
	}
	return x.Service.FetchServerInfo(ctx)
}

func (x *serviceFake) ForgetRoom(ctx context.Context, rid id.RoomID) error {
	if x.ForgetRoomFn != nil {
		return x.ForgetRoomFn(ctx, rid)
	}
	return x.Service.ForgetRoom(ctx, rid)
}

func (x *serviceFake) ForwardMessages(ctx context.Context, to id.RoomID, from id.RoomID, events []id.EventID) error {
	if x.ForwardMessagesFn != nil {
		return x.ForwardMessagesFn(ctx, to, from, events)
	}
	return x.Service.ForwardMessages(ctx, to, from, events)
}

func (x *serviceFake) GenerateLoginToken(ctx context.Context, auth *uia.Auth) (mxmodel.LoginToken, error) {
	if x.GenerateLoginTokenFn != nil {
		return x.GenerateLoginTokenFn(ctx, auth)
	}
	return x.Service.GenerateLoginToken(ctx, auth)
}

func (x *serviceFake) GetAccountDataSource(ctx context.Context) (*mxmodel.AccountDataSource, error) {
	if x.GetAccountDataSourceFn != nil {
		return x.GetAccountDataSourceFn(ctx)
	}
	return x.Service.GetAccountDataSource(ctx)
}

func (x *serviceFake) GetAccountModeration(ctx context.Context, userID id.UserID) (mxmodel.AccountModeration, bool, error) {
	if x.ModerationAPI != nil {
		return x.ModerationAPI.GetAccountModeration(ctx, userID)
	}
	return x.Service.GetAccountModeration(ctx, userID)
}

func (x *serviceFake) GetCustomEmojiPacks(ctx context.Context, roomID id.RoomID) []state.CustomEmojiPack {
	if x.GetCustomEmojiPacksFn != nil {
		return x.GetCustomEmojiPacksFn(ctx, roomID)
	}
	return x.Service.GetCustomEmojiPacks(ctx, roomID)
}

func (x *serviceFake) GetKnockRequests(ctx context.Context, roomID id.RoomID) []mxmodel.KnockRequest {
	if x.GetKnockRequestsFn != nil {
		return x.GetKnockRequestsFn(ctx, roomID)
	}
	return x.Service.GetKnockRequests(ctx, roomID)
}

func (x *serviceFake) GetMutualRooms(ctx context.Context, userID id.UserID) (*mxmodel.MutualRoomsResult, error) {
	if x.GetMutualRoomsFn != nil {
		return x.GetMutualRoomsFn(ctx, userID)
	}
	return x.Service.GetMutualRooms(ctx, userID)
}

func (x *serviceFake) GetOwnDevices(ctx context.Context) ([]mxmodel.OwnDeviceInfo, error) {
	if x.GetOwnDevicesFn != nil {
		return x.GetOwnDevicesFn(ctx)
	}
	return x.Service.GetOwnDevices(ctx)
}

func (x *serviceFake) GetOwnRoomProfile(ctx context.Context, roomID id.RoomID) mxmodel.OwnRoomProfile {
	if x.GetOwnRoomProfileFn != nil {
		return x.GetOwnRoomProfileFn(ctx, roomID)
	}
	return x.Service.GetOwnRoomProfile(ctx, roomID)
}

func (x *serviceFake) GetOwnTimeZone(ctx context.Context) (string, error) {
	if x.GetOwnTimeZoneFn != nil {
		return x.GetOwnTimeZoneFn(ctx)
	}
	return x.Service.GetOwnTimeZone(ctx)
}

func (x *serviceFake) GetReactionDetails(ctx context.Context, roomID id.RoomID, eventID id.EventID, key string) mxmodel.ReactionDetails {
	if x.GetReactionDetailsFn != nil {
		return x.GetReactionDetailsFn(ctx, roomID, eventID, key)
	}
	return x.Service.GetReactionDetails(ctx, roomID, eventID, key)
}

func (x *serviceFake) GetRoomAccountDataSource(ctx context.Context, roomID id.RoomID) (*mxmodel.AccountDataSource, error) {
	if x.GetRoomAccountDataSourceFn != nil {
		return x.GetRoomAccountDataSourceFn(ctx, roomID)
	}
	return x.Service.GetRoomAccountDataSource(ctx, roomID)
}

func (x *serviceFake) GetRoomModerationCaps(ctx context.Context, roomID id.RoomID) mxmodel.RoomModerationCaps {
	if x.GetRoomModerationCapsFn != nil {
		return x.GetRoomModerationCapsFn(ctx, roomID)
	}
	return x.Service.GetRoomModerationCaps(ctx, roomID)
}

func (x *serviceFake) GetRoomPowerLevels(ctx context.Context, roomID id.RoomID) mxmodel.RoomPowerLevelsSnapshot {
	if x.GetRoomPowerLevelsFn != nil {
		return x.GetRoomPowerLevelsFn(ctx, roomID)
	}
	return x.Service.GetRoomPowerLevels(ctx, roomID)
}

func (x *serviceFake) GetRoomSource(ctx context.Context, roomID id.RoomID) (*mxmodel.RoomSource, error) {
	if x.GetRoomSourceFn != nil {
		return x.GetRoomSourceFn(ctx, roomID)
	}
	return x.Service.GetRoomSource(ctx, roomID)
}

func (x *serviceFake) GetRoomSummary(ctx context.Context, roomIDOrAlias string, via []string) (*state.SpaceChildRoom, error) {
	if x.GetRoomSummaryFn != nil {
		return x.GetRoomSummaryFn(ctx, roomIDOrAlias, via)
	}
	return x.Service.GetRoomSummary(ctx, roomIDOrAlias, via)
}

func (x *serviceFake) GetStickerEventDetails(ctx context.Context, roomID id.RoomID, eventID id.EventID, mxc id.ContentURIString) mxmodel.ReactionDetails {
	if x.GetStickerEventDetailsFn != nil {
		return x.GetStickerEventDetailsFn(ctx, roomID, eventID, mxc)
	}
	return x.Service.GetStickerEventDetails(ctx, roomID, eventID, mxc)
}

func (x *serviceFake) GetStickerPacks(ctx context.Context, roomID id.RoomID) []state.CustomEmojiPack {
	if x.GetStickerPacksFn != nil {
		return x.GetStickerPacksFn(ctx, roomID)
	}
	return x.Service.GetStickerPacks(ctx, roomID)
}

func (x *serviceFake) GetUserEncryptionInfo(ctx context.Context, userID id.UserID) (*mxmodel.UserEncryptionInfo, error) {
	if x.GetUserEncryptionInfoFn != nil {
		return x.GetUserEncryptionInfoFn(ctx, userID)
	}
	return x.Service.GetUserEncryptionInfo(ctx, userID)
}

func (x *serviceFake) GetUserProfile(ctx context.Context, userID id.UserID, roomID id.RoomID) (mxmodel.UserProfile, error) {
	if x.GetUserProfileFn != nil {
		return x.GetUserProfileFn(ctx, userID, roomID)
	}
	return x.Service.GetUserProfile(ctx, userID, roomID)
}

func (x *serviceFake) GetUserProperties(ctx context.Context, userID id.UserID) (string, error) {
	if x.GetUserPropertiesFn != nil {
		return x.GetUserPropertiesFn(ctx, userID)
	}
	return x.Service.GetUserProperties(ctx, userID)
}

func (x *serviceFake) IgnoreUser(ctx context.Context, userID id.UserID) error {
	if x.IgnoreUserFn != nil {
		return x.IgnoreUserFn(ctx, userID)
	}
	return x.Service.IgnoreUser(ctx, userID)
}

func (x *serviceFake) InviteTarget(ctx context.Context, roomID id.RoomID, target string, locale string) (mxmodel.InviteHistoryNotice, error) {
	if x.InviteTargetFn != nil {
		return x.InviteTargetFn(ctx, roomID, target, locale)
	}
	return x.Service.InviteTarget(ctx, roomID, target, locale)
}

func (x *serviceFake) JoinRoom(ctx context.Context, roomIDOrAlias string, via []string) (id.RoomID, error) {
	if x.JoinRoomFn != nil {
		return x.JoinRoomFn(ctx, roomIDOrAlias, via)
	}
	return x.Service.JoinRoom(ctx, roomIDOrAlias, via)
}

func (x *serviceFake) JumpToDate(ctx context.Context, roomID id.RoomID, paneID string, day time.Time) (id.EventID, error) {
	if x.JumpToDateFn != nil {
		return x.JumpToDateFn(ctx, roomID, paneID, day)
	}
	return x.Service.JumpToDate(ctx, roomID, paneID, day)
}

func (x *serviceFake) KickUserWithOptions(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error {
	if x.KickUserWithOptionsFn != nil {
		return x.KickUserWithOptionsFn(ctx, roomID, userID, reason, redactEvents)
	}
	return x.Service.KickUserWithOptions(ctx, roomID, userID, reason, redactEvents)
}

func (x *serviceFake) LeaveAndForgetRoom(ctx context.Context, rid id.RoomID) error {
	if x.LeaveAndForgetRoomFn != nil {
		return x.LeaveAndForgetRoomFn(ctx, rid)
	}
	return x.Service.LeaveAndForgetRoom(ctx, rid)
}

func (x *serviceFake) LeaveRoom(ctx context.Context, roomID id.RoomID) error {
	if x.LeaveRoomFn != nil {
		return x.LeaveRoomFn(ctx, roomID)
	}
	return x.Service.LeaveRoom(ctx, roomID)
}

func (x *serviceFake) Login(ctx context.Context, homeserver string, username string, password string) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.Login(ctx, homeserver, username, password)
	}
	return x.Service.Login(ctx, homeserver, username, password)
}

func (x *serviceFake) LoginBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.LoginBrowser(ctx, info, copyFn, browser)
	}
	return x.Service.LoginBrowser(ctx, info, copyFn, browser)
}

func (x *serviceFake) LoginDeviceCode(ctx context.Context, info *mxmodel.LoginInfo, onCode func(mxmodel.DeviceCode)) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.LoginDeviceCode(ctx, info, onCode)
	}
	return x.Service.LoginDeviceCode(ctx, info, onCode)
}

func (x *serviceFake) LoginWithToken(ctx context.Context, info *mxmodel.LoginInfo, token string) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.LoginWithToken(ctx, info, token)
	}
	return x.Service.LoginWithToken(ctx, info, token)
}

func (x *serviceFake) LogoutAll(ctx context.Context) error {
	if x.LogoutAllFn != nil {
		return x.LogoutAllFn(ctx)
	}
	return x.Service.LogoutAll(ctx)
}

func (x *serviceFake) MarkSpaceRead(ctx context.Context, spaceID id.RoomID) (mxmodel.SpaceReadResult, error) {
	if x.MarkSpaceReadFn != nil {
		return x.MarkSpaceReadFn(ctx, spaceID)
	}
	return x.Service.MarkSpaceRead(ctx, spaceID)
}

func (x *serviceFake) MoveSpaceChild(ctx context.Context, spaceID id.RoomID, childID id.RoomID, delta int) error {
	if x.MoveSpaceChildFn != nil {
		return x.MoveSpaceChildFn(ctx, spaceID, childID, delta)
	}
	return x.Service.MoveSpaceChild(ctx, spaceID, childID, delta)
}

func (x *serviceFake) OpenTimeline(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
	if x.OpenTimelineFn != nil {
		return x.OpenTimelineFn(ctx, req)
	}
	return x.Service.OpenTimeline(ctx, req)
}

func (x *serviceFake) PeekURLPreview(rawURL string) *state.LinkPreview {
	if x.URLPreviewAPI != nil {
		return x.URLPreviewAPI.PeekURLPreview(rawURL)
	}
	return x.Service.PeekURLPreview(rawURL)
}

func (x *serviceFake) PinMessage(ctx context.Context, roomID id.RoomID, paneID string, eventID id.EventID) error {
	if x.PinMessageFn != nil {
		return x.PinMessageFn(ctx, roomID, paneID, eventID)
	}
	return x.Service.PinMessage(ctx, roomID, paneID, eventID)
}

func (x *serviceFake) PreviewRoomEventContext(ctx context.Context, roomID id.RoomID, eventID id.EventID) (*mxmodel.HistoryPreview, error) {
	if x.PreviewRoomEventContextFn != nil {
		return x.PreviewRoomEventContextFn(ctx, roomID, eventID)
	}
	return x.Service.PreviewRoomEventContext(ctx, roomID, eventID)
}

func (x *serviceFake) PreviewRoomHistory(ctx context.Context, roomID id.RoomID, from string) (*mxmodel.HistoryPreview, error) {
	if x.PreviewRoomHistoryFn != nil {
		return x.PreviewRoomHistoryFn(ctx, roomID, from)
	}
	return x.Service.PreviewRoomHistory(ctx, roomID, from)
}

func (x *serviceFake) RefreshOwnAccountProfile(ctx context.Context) (mxmodel.OwnRoomProfile, error) {
	if x.RefreshOwnAccountProfileFn != nil {
		return x.RefreshOwnAccountProfileFn(ctx)
	}
	return x.Service.RefreshOwnAccountProfile(ctx)
}

func (x *serviceFake) Register(ctx context.Context, req mxmodel.RegisterRequest) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.Register(ctx, req)
	}
	return x.Service.Register(ctx, req)
}

func (x *serviceFake) RegisterBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.RegisterBrowser(ctx, info, copyFn, browser)
	}
	return x.Service.RegisterBrowser(ctx, info, copyFn, browser)
}

func (x *serviceFake) RegisterGuest(ctx context.Context, homeserverURL string) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.RegisterGuest(ctx, homeserverURL)
	}
	return x.Service.RegisterGuest(ctx, homeserverURL)
}

func (x *serviceFake) RejectInvite(ctx context.Context, roomID id.RoomID) error {
	if x.RejectInviteFn != nil {
		return x.RejectInviteFn(ctx, roomID)
	}
	return x.Service.RejectInvite(ctx, roomID)
}

func (x *serviceFake) RejectInviteAndIgnoreInviter(ctx context.Context, roomID id.RoomID) error {
	if x.RejectInviteAndIgnoreInviterFn != nil {
		return x.RejectInviteAndIgnoreInviterFn(ctx, roomID)
	}
	return x.Service.RejectInviteAndIgnoreInviter(ctx, roomID)
}

func (x *serviceFake) ReloadTimeline(ctx context.Context, roomID id.RoomID, paneID string) error {
	if x.ReloadTimelineFn != nil {
		return x.ReloadTimelineFn(ctx, roomID, paneID)
	}
	return x.Service.ReloadTimeline(ctx, roomID, paneID)
}

func (x *serviceFake) ReloginBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error {
	if x.ReloginAPI != nil {
		return x.ReloginAPI.ReloginBrowser(ctx, info, copyFn, browser)
	}
	return x.Service.ReloginBrowser(ctx, info, copyFn, browser)
}

func (x *serviceFake) ReloginInfo(ctx context.Context) (*mxmodel.LoginInfo, error) {
	if x.ReloginAPI != nil {
		return x.ReloginAPI.ReloginInfo(ctx)
	}
	return x.Service.ReloginInfo(ctx)
}

func (x *serviceFake) ReloginPassword(ctx context.Context, password string) error {
	if x.ReloginAPI != nil {
		return x.ReloginAPI.ReloginPassword(ctx, password)
	}
	return x.Service.ReloginPassword(ctx, password)
}

func (x *serviceFake) RemoveRoomPolicyServer(ctx context.Context, roomID id.RoomID) error {
	if x.RemoveRoomPolicyServerFn != nil {
		return x.RemoveRoomPolicyServerFn(ctx, roomID)
	}
	return x.Service.RemoveRoomPolicyServer(ctx, roomID)
}

func (x *serviceFake) RemoveSpaceChild(ctx context.Context, spaceID id.RoomID, childID id.RoomID, revokeMembers bool) error {
	if x.RemoveSpaceChildFn != nil {
		return x.RemoveSpaceChildFn(ctx, spaceID, childID, revokeMembers)
	}
	return x.Service.RemoveSpaceChild(ctx, spaceID, childID, revokeMembers)
}

func (x *serviceFake) RenameOwnDevice(ctx context.Context, deviceID id.DeviceID, name string) error {
	if x.RenameOwnDeviceFn != nil {
		return x.RenameOwnDeviceFn(ctx, deviceID, name)
	}
	return x.Service.RenameOwnDevice(ctx, deviceID, name)
}

func (x *serviceFake) ReorderTopLevelSpace(ctx context.Context, spaceID id.RoomID, toIndex int) error {
	if x.ReorderTopLevelSpaceFn != nil {
		return x.ReorderTopLevelSpaceFn(ctx, spaceID, toIndex)
	}
	return x.Service.ReorderTopLevelSpace(ctx, spaceID, toIndex)
}

func (x *serviceFake) ResetOwnRoomProfile(ctx context.Context, roomID id.RoomID) (mxmodel.OwnRoomProfile, error) {
	if x.ResetOwnRoomProfileFn != nil {
		return x.ResetOwnRoomProfileFn(ctx, roomID)
	}
	return x.Service.ResetOwnRoomProfile(ctx, roomID)
}

func (x *serviceFake) ResetUserMasterKeyTOFU(ctx context.Context, userID id.UserID, masterKey string) (*mxmodel.UserEncryptionInfo, error) {
	if x.ResetUserMasterKeyTOFUFn != nil {
		return x.ResetUserMasterKeyTOFUFn(ctx, userID, masterKey)
	}
	return x.Service.ResetUserMasterKeyTOFU(ctx, userID, masterKey)
}

func (x *serviceFake) Resumed() {
	if x.ConnAPI != nil {
		x.ConnAPI.Resumed()
		return
	}
	x.Service.Resumed()
}

func (x *serviceFake) RevealMedia(roomID id.RoomID, eventID id.EventID) {
	if x.MediaPreviewAPI != nil {
		x.MediaPreviewAPI.RevealMedia(roomID, eventID)
		return
	}
	x.Service.RevealMedia(roomID, eventID)
}

func (x *serviceFake) RevokeThirdPartyInvite(ctx context.Context, roomID id.RoomID, token string) error {
	if x.RevokeThirdPartyInviteFn != nil {
		return x.RevokeThirdPartyInviteFn(ctx, roomID, token)
	}
	return x.Service.RevokeThirdPartyInvite(ctx, roomID, token)
}

func (x *serviceFake) RoomHistorySharing(roomID id.RoomID) mxmodel.HistorySharing {
	if x.RoomHistorySharingFn != nil {
		return x.RoomHistorySharingFn(roomID)
	}
	return x.Service.RoomHistorySharing(roomID)
}

func (x *serviceFake) RoomJoinRule(roomID id.RoomID) event.JoinRule {
	if x.RoomJoinRuleFn != nil {
		return x.RoomJoinRuleFn(roomID)
	}
	return x.Service.RoomJoinRule(roomID)
}

func (x *serviceFake) RoomMediaPreview(roomID id.RoomID) state.MediaPreviewConfig {
	if x.MediaPreviewAPI != nil {
		return x.MediaPreviewAPI.RoomMediaPreview(roomID)
	}
	return x.Service.RoomMediaPreview(roomID)
}

func (x *serviceFake) ScheduleText(ctx context.Context, roomID id.RoomID, draft mxrich.Draft, rel mxmodel.Relation, formatted bool, previews []*event.BeeperLinkPreview, sendAt time.Time) error {
	if x.ScheduleTextFn != nil {
		return x.ScheduleTextFn(ctx, roomID, draft, rel, formatted, previews, sendAt)
	}
	return x.Service.ScheduleText(ctx, roomID, draft, rel, formatted, previews, sendAt)
}

func (x *serviceFake) SendGallery(ctx context.Context, roomID id.RoomID, gallery mxmodel.Gallery) error {
	if x.ComposerAPI != nil {
		return x.ComposerAPI.SendGallery(ctx, roomID, gallery)
	}
	return x.Service.SendGallery(ctx, roomID, gallery)
}

func (x *serviceFake) SendMedia(ctx context.Context, roomID id.RoomID, media *mxmedia.UploadedMedia, caption mxrich.Draft, formatted bool, rel mxmodel.Relation) error {
	if x.SendMediaFn != nil {
		return x.SendMediaFn(ctx, roomID, media, caption, formatted, rel)
	}
	if x.ComposerAPI != nil {
		return x.ComposerAPI.SendMedia(ctx, roomID, media, caption, formatted, rel)
	}
	if x.VoiceAPI != nil {
		return x.VoiceAPI.SendMedia(ctx, roomID, media, caption, formatted, rel)
	}
	return x.Service.SendMedia(ctx, roomID, media, caption, formatted, rel)
}

func (x *serviceFake) SendPoll(ctx context.Context, roomID id.RoomID, draft mxmodel.PollDraft, rel mxmodel.Relation) error {
	if x.SendPollFn != nil {
		return x.SendPollFn(ctx, roomID, draft, rel)
	}
	return x.Service.SendPoll(ctx, roomID, draft, rel)
}

func (x *serviceFake) SendScheduledNow(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error {
	if x.SendScheduledNowFn != nil {
		return x.SendScheduledNowFn(ctx, roomID, delayID)
	}
	return x.Service.SendScheduledNow(ctx, roomID, delayID)
}

func (x *serviceFake) SendSticker(ctx context.Context, roomID id.RoomID, sticker state.CustomEmoji, sourcePack *mxmodel.ImageSourcePackRef, rel mxmodel.Relation) error {
	if x.ComposerAPI != nil {
		return x.ComposerAPI.SendSticker(ctx, roomID, sticker, sourcePack, rel)
	}
	return x.Service.SendSticker(ctx, roomID, sticker, sourcePack, rel)
}

func (x *serviceFake) SendText(ctx context.Context, roomID id.RoomID, draft mxrich.Draft, rel mxmodel.Relation, formatted bool, previews []*event.BeeperLinkPreview) error {
	if x.ComposerAPI != nil {
		return x.ComposerAPI.SendText(ctx, roomID, draft, rel, formatted, previews)
	}
	return x.Service.SendText(ctx, roomID, draft, rel, formatted, previews)
}

func (x *serviceFake) ServerCapabilities() mxmodel.ServerCapabilities {
	if x.ServerCapabilitiesFn != nil {
		return x.ServerCapabilitiesFn()
	}
	return x.Service.ServerCapabilities()
}

func (x *serviceFake) SessionEnded() bool {
	if x.ConnAPI != nil {
		return x.ConnAPI.SessionEnded()
	}
	return x.Service.SessionEnded()
}

func (x *serviceFake) SetAccountLocked(ctx context.Context, userID id.UserID, locked bool) error {
	if x.ModerationAPI != nil {
		return x.ModerationAPI.SetAccountLocked(ctx, userID, locked)
	}
	return x.Service.SetAccountLocked(ctx, userID, locked)
}

func (x *serviceFake) SetAccountSuspended(ctx context.Context, userID id.UserID, suspended bool) error {
	if x.ModerationAPI != nil {
		return x.ModerationAPI.SetAccountSuspended(ctx, userID, suspended)
	}
	return x.Service.SetAccountSuspended(ctx, userID, suspended)
}

func (x *serviceFake) SetBlockInvites(ctx context.Context, block bool) error {
	if x.SetBlockInvitesFn != nil {
		return x.SetBlockInvitesFn(ctx, block)
	}
	return x.Service.SetBlockInvites(ctx, block)
}

func (x *serviceFake) SetEmailNotifications(ctx context.Context, address string, on bool, lang string) error {
	if x.EmailAPI != nil {
		return x.EmailAPI.SetEmailNotifications(ctx, address, on, lang)
	}
	return x.Service.SetEmailNotifications(ctx, address, on, lang)
}

func (x *serviceFake) SetInviteAvatars(ctx context.Context, v state.MediaPreviewValue) error {
	if x.MediaPreviewAPI != nil {
		return x.MediaPreviewAPI.SetInviteAvatars(ctx, v)
	}
	return x.Service.SetInviteAvatars(ctx, v)
}

func (x *serviceFake) SetMediaPreviews(ctx context.Context, v state.MediaPreviewValue) error {
	if x.MediaPreviewAPI != nil {
		return x.MediaPreviewAPI.SetMediaPreviews(ctx, v)
	}
	return x.Service.SetMediaPreviews(ctx, v)
}

func (x *serviceFake) SetOwnBio(ctx context.Context, bio mxrich.Draft) error {
	if x.SetOwnBioFn != nil {
		return x.SetOwnBioFn(ctx, bio)
	}
	return x.Service.SetOwnBio(ctx, bio)
}

func (x *serviceFake) SetOwnPronouns(ctx context.Context, summary string) error {
	if x.SetOwnPronounsFn != nil {
		return x.SetOwnPronounsFn(ctx, summary)
	}
	return x.Service.SetOwnPronouns(ctx, summary)
}

func (x *serviceFake) SetOwnRoomAvatar(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string) (id.ContentURIString, error) {
	if x.SetOwnRoomAvatarFn != nil {
		return x.SetOwnRoomAvatarFn(ctx, roomID, filePath, filename, mimeHint)
	}
	return x.Service.SetOwnRoomAvatar(ctx, roomID, filePath, filename, mimeHint)
}

func (x *serviceFake) SetOwnRoomDisplayName(ctx context.Context, roomID id.RoomID, displayName string) error {
	if x.SetOwnRoomDisplayNameFn != nil {
		return x.SetOwnRoomDisplayNameFn(ctx, roomID, displayName)
	}
	return x.Service.SetOwnRoomDisplayName(ctx, roomID, displayName)
}

func (x *serviceFake) SetOwnTimeZone(ctx context.Context, tz string) error {
	if x.SetOwnTimeZoneFn != nil {
		return x.SetOwnTimeZoneFn(ctx, tz)
	}
	return x.Service.SetOwnTimeZone(ctx, tz)
}

func (x *serviceFake) SetRoomBanner(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string) (id.ContentURIString, error) {
	if x.SetRoomBannerFn != nil {
		return x.SetRoomBannerFn(ctx, roomID, filePath, filename, mimeHint)
	}
	return x.Service.SetRoomBanner(ctx, roomID, filePath, filename, mimeHint)
}

func (x *serviceFake) SetRoomGuestAccess(ctx context.Context, roomID id.RoomID, access event.GuestAccess) error {
	if x.SetRoomGuestAccessFn != nil {
		return x.SetRoomGuestAccessFn(ctx, roomID, access)
	}
	return x.Service.SetRoomGuestAccess(ctx, roomID, access)
}

func (x *serviceFake) SetRoomJoinRule(ctx context.Context, roomID id.RoomID, rule event.JoinRule) error {
	if x.SetRoomJoinRuleFn != nil {
		return x.SetRoomJoinRuleFn(ctx, roomID, rule)
	}
	return x.Service.SetRoomJoinRule(ctx, roomID, rule)
}

func (x *serviceFake) SetRoomMarkedUnread(ctx context.Context, roomID id.RoomID, unread bool) error {
	if x.SetRoomMarkedUnreadFn != nil {
		return x.SetRoomMarkedUnreadFn(ctx, roomID, unread)
	}
	return x.Service.SetRoomMarkedUnread(ctx, roomID, unread)
}

func (x *serviceFake) SetRoomMediaPreviews(ctx context.Context, roomID id.RoomID, v state.MediaPreviewValue) error {
	if x.MediaPreviewAPI != nil {
		return x.MediaPreviewAPI.SetRoomMediaPreviews(ctx, roomID, v)
	}
	return x.Service.SetRoomMediaPreviews(ctx, roomID, v)
}

func (x *serviceFake) SetRoomName(ctx context.Context, roomID id.RoomID, name string) error {
	if x.SetRoomNameFn != nil {
		return x.SetRoomNameFn(ctx, roomID, name)
	}
	return x.Service.SetRoomName(ctx, roomID, name)
}

func (x *serviceFake) SetRoomNotifyLevel(ctx context.Context, roomID id.RoomID, level state.RoomNotifyLevel) error {
	if x.SetRoomNotifyLevelFn != nil {
		return x.SetRoomNotifyLevelFn(ctx, roomID, level)
	}
	return x.Service.SetRoomNotifyLevel(ctx, roomID, level)
}

func (x *serviceFake) SetRoomPolicyServer(ctx context.Context, roomID id.RoomID, server string) (mxmodel.RoomPolicyServer, error) {
	if x.SetRoomPolicyServerFn != nil {
		return x.SetRoomPolicyServerFn(ctx, roomID, server)
	}
	return x.Service.SetRoomPolicyServer(ctx, roomID, server)
}

func (x *serviceFake) SetRoomTopic(ctx context.Context, roomID id.RoomID, topic mxrich.Draft) error {
	if x.SetRoomTopicFn != nil {
		return x.SetRoomTopicFn(ctx, roomID, topic)
	}
	return x.Service.SetRoomTopic(ctx, roomID, topic)
}

func (x *serviceFake) ShouldShowInviteAvatars() bool {
	if x.MediaPreviewAPI != nil {
		return x.MediaPreviewAPI.ShouldShowInviteAvatars()
	}
	return x.Service.ShouldShowInviteAvatars()
}

func (x *serviceFake) ShouldShowMedia(roomID id.RoomID, eventID id.EventID) bool {
	if x.MediaPreviewAPI != nil {
		return x.MediaPreviewAPI.ShouldShowMedia(roomID, eventID)
	}
	return x.Service.ShouldShowMedia(roomID, eventID)
}

func (x *serviceFake) SubscribeURLPreview(rawURL string, notify func()) func() {
	if x.URLPreviewAPI != nil {
		return x.URLPreviewAPI.SubscribeURLPreview(rawURL, notify)
	}
	return x.Service.SubscribeURLPreview(rawURL, notify)
}

func (x *serviceFake) URLPreview(ctx context.Context, roomID id.RoomID, rawURL string) (*state.LinkPreview, error) {
	if x.URLPreviewAPI != nil {
		return x.URLPreviewAPI.URLPreview(ctx, roomID, rawURL)
	}
	return x.Service.URLPreview(ctx, roomID, rawURL)
}

func (x *serviceFake) URLPreviewRetryAfter(rawURL string) (time.Duration, bool) {
	if x.URLPreviewAPI != nil {
		return x.URLPreviewAPI.URLPreviewRetryAfter(rawURL)
	}
	return x.Service.URLPreviewRetryAfter(rawURL)
}

func (x *serviceFake) URLPreviewRetryGeneration() uint64 {
	if x.URLPreviewAPI != nil {
		return x.URLPreviewAPI.URLPreviewRetryGeneration()
	}
	return x.Service.URLPreviewRetryGeneration()
}

func (x *serviceFake) URLPreviewsAllowed(roomID id.RoomID) bool {
	if x.URLPreviewAPI != nil {
		return x.URLPreviewAPI.URLPreviewsAllowed(roomID)
	}
	return x.Service.URLPreviewsAllowed(roomID)
}

func (x *serviceFake) UnignoreUser(ctx context.Context, userID id.UserID) error {
	if x.UnignoreUserFn != nil {
		return x.UnignoreUserFn(ctx, userID)
	}
	return x.Service.UnignoreUser(ctx, userID)
}

func (x *serviceFake) UnpinMessage(ctx context.Context, roomID id.RoomID, paneID string, eventID id.EventID) error {
	if x.UnpinMessageFn != nil {
		return x.UnpinMessageFn(ctx, roomID, paneID, eventID)
	}
	return x.Service.UnpinMessage(ctx, roomID, paneID, eventID)
}

func (x *serviceFake) UpdateRoomPowerLevels(ctx context.Context, roomID id.RoomID, patch mxmodel.RoomPowerLevelsPatch) error {
	if x.UpdateRoomPowerLevelsFn != nil {
		return x.UpdateRoomPowerLevelsFn(ctx, roomID, patch)
	}
	return x.Service.UpdateRoomPowerLevels(ctx, roomID, patch)
}

func (x *serviceFake) UpgradeGuest(ctx context.Context, req mxmodel.RegisterRequest) error {
	if x.UpgradeGuestFn != nil {
		return x.UpgradeGuestFn(ctx, req)
	}
	return x.Service.UpgradeGuest(ctx, req)
}

func (x *serviceFake) UpgradeRoomVersion(ctx context.Context, roomID id.RoomID, newVersion id.RoomVersion) (id.RoomID, error) {
	if x.UpgradeRoomVersionFn != nil {
		return x.UpgradeRoomVersionFn(ctx, roomID, newVersion)
	}
	return x.Service.UpgradeRoomVersion(ctx, roomID, newVersion)
}

func (x *serviceFake) UploadMedia(ctx context.Context, roomID id.RoomID, filePath string, filename string, mimeHint string, onProgress func(mxmedia.UploadProgress)) (*mxmedia.UploadedMedia, error) {
	if x.UploadMediaFn != nil {
		return x.UploadMediaFn(ctx, roomID, filePath, filename, mimeHint, onProgress)
	}
	return x.Service.UploadMedia(ctx, roomID, filePath, filename, mimeHint, onProgress)
}

func (x *serviceFake) UploadVoice(ctx context.Context, roomID id.RoomID, filePath string, rec voicemsg.Result, onProgress func(mxmedia.UploadProgress)) (*mxmedia.UploadedMedia, error) {
	if x.VoiceAPI != nil {
		return x.VoiceAPI.UploadVoice(ctx, roomID, filePath, rec, onProgress)
	}
	return x.Service.UploadVoice(ctx, roomID, filePath, rec, onProgress)
}

func (x *serviceFake) Verify(ctx context.Context, recoveryKey string) error {
	if x.LoginAPI != nil {
		return x.LoginAPI.Verify(ctx, recoveryKey)
	}
	return x.Service.Verify(ctx, recoveryKey)
}

func (x *serviceFake) WarmRoomBackground(ctx context.Context, roomID id.RoomID) {
	if x.WarmRoomBackgroundFn != nil {
		x.WarmRoomBackgroundFn(ctx, roomID)
		return
	}
	x.Service.WarmRoomBackground(ctx, roomID)
}

func (x *trustFake) CanChangeRecoveryKey() bool {
	if x.f.RecoveryAPI != nil {
		return x.f.RecoveryAPI.CanChangeRecoveryKey()
	}
	return x.Trust.CanChangeRecoveryKey()
}

func (x *trustFake) ChangeRecoveryKey(ctx context.Context, recoveryKey string) error {
	if x.f.RecoveryAPI != nil {
		return x.f.RecoveryAPI.ChangeRecoveryKey(ctx, recoveryKey)
	}
	return x.Trust.ChangeRecoveryKey(ctx, recoveryKey)
}

func (x *trustFake) DiscardRecovery(recoveryKey string) {
	if x.f.RecoveryAPI != nil {
		x.f.RecoveryAPI.DiscardRecovery(recoveryKey)
		return
	}
	x.Trust.DiscardRecovery(recoveryKey)
}

func (x *trustFake) PrepareEncryptionReset() (string, error) {
	if x.f.RecoveryAPI != nil {
		return x.f.RecoveryAPI.PrepareEncryptionReset()
	}
	return x.Trust.PrepareEncryptionReset()
}

func (x *trustFake) PrepareRecoveryKey() (string, error) {
	if x.f.RecoveryAPI != nil {
		return x.f.RecoveryAPI.PrepareRecoveryKey()
	}
	return x.Trust.PrepareRecoveryKey()
}

func (x *trustFake) RerequestSession(ctx context.Context, roomID id.RoomID, sessionID id.SessionID, sender id.UserID) error {
	if x.f.RerequestSessionFn != nil {
		return x.f.RerequestSessionFn(ctx, roomID, sessionID, sender)
	}
	return x.Trust.RerequestSession(ctx, roomID, sessionID, sender)
}

func (x *trustFake) ResetEncryption(ctx context.Context, recoveryKey string, auth *uia.Auth) error {
	if x.f.RecoveryAPI != nil {
		return x.f.RecoveryAPI.ResetEncryption(ctx, recoveryKey, auth)
	}
	return x.Trust.ResetEncryption(ctx, recoveryKey, auth)
}

func (x *trustFake) StartSelfVerification(ctx context.Context) error {
	if x.f.StartSelfVerificationFn != nil {
		return x.f.StartSelfVerificationFn(ctx)
	}
	return x.Trust.StartSelfVerification(ctx)
}

func (x *callsFake) RTCSupport() mxmodel.RTCSupport {
	if x.f.RTCSupportFn != nil {
		return x.f.RTCSupportFn()
	}
	return x.Calls.RTCSupport()
}

func (x *roomStateFake) BotCommands(roomID id.RoomID) []mxmodel.BotCommand {
	if x.f.BotCommandsFn != nil {
		return x.f.BotCommandsFn(roomID)
	}
	return x.RoomState.BotCommands(roomID)
}

func (x *roomStateFake) KnockCount(roomID id.RoomID) int {
	if x.f.KnockCountFn != nil {
		return x.f.KnockCountFn(roomID)
	}
	return x.RoomState.KnockCount(roomID)
}

func (x *roomStateFake) ThirdPartyInviteCount(roomID id.RoomID) int {
	if x.f.ThirdPartyInviteCountFn != nil {
		return x.f.ThirdPartyInviteCountFn(roomID)
	}
	return x.RoomState.ThirdPartyInviteCount(roomID)
}

func (x *roomStateFake) ThirdPartyInvites(ctx context.Context, roomID id.RoomID) []mxmodel.ThirdPartyInvite {
	if x.f.ThirdPartyInvitesFn != nil {
		return x.f.ThirdPartyInvitesFn(ctx, roomID)
	}
	return x.RoomState.ThirdPartyInvites(ctx, roomID)
}

func (x *mediaFake) CachedMediaFile(ctx context.Context, ref mxmedia.FileRef) (string, bool) {
	if x.Media == nil {
		return "", false
	}
	return x.Media.CachedMediaFile(ctx, ref)
}

func (x *mediaFake) ClearFailure(ref mxmedia.Ref) {
	if x.Media == nil {
		return
	}
	x.Media.ClearFailure(ref)
}

func (x *mediaFake) DiscardPartialDownload(mxc id.ContentURIString, encFile *event.EncryptedFileInfo) {
	if x.Media == nil {
		return
	}
	x.Media.DiscardPartialDownload(mxc, encFile)
}

func (x *mediaFake) DownloadAttachment(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo, filename string, destDir string, expectedSize int64, onProgress func(downloaded int64, total int64)) (string, error) {
	if x.Media == nil {
		return "", mxerr.ErrClientUnavailable
	}
	return x.Media.DownloadAttachment(ctx, mxc, encFile, filename, destDir, expectedSize, onProgress)
}

func (x *mediaFake) ExternalRetryAfter(rawURL string) time.Duration {
	if x.Media == nil {
		return 0
	}
	return x.Media.ExternalRetryAfter(rawURL)
}

func (x *mediaFake) Fetch(ctx context.Context, ref mxmedia.Ref) (*mxmedia.Image, error) {
	if x.Media == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return x.Media.Fetch(ctx, ref)
}

func (x *mediaFake) FetchBoundedBytes(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo, maxBytes int64) ([]byte, error) {
	if x.f.FetchBoundedBytesFn != nil {
		return x.f.FetchBoundedBytesFn(ctx, mxc, encFile, maxBytes)
	}
	if x.Media == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return x.Media.FetchBoundedBytes(ctx, mxc, encFile, maxBytes)
}

func (x *mediaFake) FetchExternal(ctx context.Context, rawURL string) (*mxmedia.Image, error) {
	if x.Media == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return x.Media.FetchExternal(ctx, rawURL)
}

func (x *mediaFake) FetchOriginalBytes(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo) ([]byte, string, error) {
	if x.Media == nil {
		return nil, "", mxerr.ErrClientUnavailable
	}
	return x.Media.FetchOriginalBytes(ctx, mxc, encFile)
}

func (x *mediaFake) FetchWithProgress(ctx context.Context, ref mxmedia.Ref, onProgress func(done int64, total int64)) (*mxmedia.Image, error) {
	if x.Media == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	return x.Media.FetchWithProgress(ctx, ref, onProgress)
}

func (x *mediaFake) InvalidateMediaFile(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo) {
	if x.Media == nil {
		return
	}
	x.Media.InvalidateMediaFile(ctx, mxc, encFile)
}

func (x *mediaFake) InvalidateOriginal(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo) {
	if x.Media == nil {
		return
	}
	x.Media.InvalidateOriginal(ctx, mxc, encFile)
}

func (x *mediaFake) MediaFile(ctx context.Context, ref mxmedia.FileRef, onProgress func(downloaded int64, total int64)) (string, error) {
	if x.f.MediaFileFn != nil {
		return x.f.MediaFileFn(ctx, ref, onProgress)
	}
	if x.Media == nil {
		return "", mxerr.ErrClientUnavailable
	}
	return x.Media.MediaFile(ctx, ref, onProgress)
}

func (x *mediaFake) OpenStream(ctx context.Context, ref mxmedia.FileRef) (mxmedia.Stream, bool) {
	if x.Media == nil {
		return nil, false
	}
	return x.Media.OpenStream(ctx, ref)
}

func (x *mediaFake) Peek(ref mxmedia.Ref) *mxmedia.Image {
	if x.Media == nil {
		return nil
	}
	return x.Media.Peek(ref)
}

func (x *mediaFake) PeekExternal(rawURL string) *mxmedia.Image {
	if x.Media == nil {
		return nil
	}
	return x.Media.PeekExternal(rawURL)
}

func (x *mediaFake) RetryAfter(ref mxmedia.Ref) (time.Duration, bool) {
	if x.Media == nil {
		return 0, false
	}
	return x.Media.RetryAfter(ref)
}

func (x *mediaFake) RetryGeneration() uint64 {
	if x.Media == nil {
		return 0
	}
	return x.Media.RetryGeneration()
}

func (x *mediaFake) SaveAttachmentAs(ctx context.Context, mxc id.ContentURIString, encFile *event.EncryptedFileInfo, path string, expectedSize int64, onProgress func(downloaded int64, total int64)) (string, error) {
	if x.Media == nil {
		return "", mxerr.ErrClientUnavailable
	}
	return x.Media.SaveAttachmentAs(ctx, mxc, encFile, path, expectedSize, onProgress)
}

func (x *identityFake) AcceptIdentityTerms(ctx context.Context, baseURL string, urls []string) error {
	if x.f.IdentityAPI != nil {
		return x.f.IdentityAPI.AcceptIdentityTerms(ctx, baseURL, urls)
	}
	return x.Identity.AcceptIdentityTerms(ctx, baseURL, urls)
}

func (x *identityFake) AddThreePID(ctx context.Context, v *mxmodel.ThreePIDValidation, auth *uia.Auth) error {
	if x.f.ThreePIDAPI != nil {
		return x.f.ThreePIDAPI.AddThreePID(ctx, v, auth)
	}
	return x.Identity.AddThreePID(ctx, v, auth)
}

func (x *identityFake) BindThreePID(ctx context.Context, v *mxmodel.ThreePIDValidation, locale string) error {
	if x.f.DiscoveryAPI != nil {
		return x.f.DiscoveryAPI.BindThreePID(ctx, v, locale)
	}
	return x.Identity.BindThreePID(ctx, v, locale)
}

func (x *identityFake) ConnectIdentityServer(ctx context.Context, rawURL string, locale string) (string, error) {
	if x.f.IdentityAPI != nil {
		return x.f.IdentityAPI.ConnectIdentityServer(ctx, rawURL, locale)
	}
	return x.Identity.ConnectIdentityServer(ctx, rawURL, locale)
}

func (x *identityFake) DeleteThreePID(ctx context.Context, p mxmodel.ThreePID) error {
	if x.f.ThreePIDAPI != nil {
		return x.f.ThreePIDAPI.DeleteThreePID(ctx, p)
	}
	return x.Identity.DeleteThreePID(ctx, p)
}

func (x *identityFake) DisconnectIdentityServer(ctx context.Context) error {
	if x.f.IdentityAPI != nil {
		return x.f.IdentityAPI.DisconnectIdentityServer(ctx)
	}
	return x.Identity.DisconnectIdentityServer(ctx)
}

func (x *identityFake) IdentityServerState() state.IdentityServerState {
	if x.f.IdentityAPI != nil {
		return x.f.IdentityAPI.IdentityServerState()
	}
	return x.Identity.IdentityServerState()
}

func (x *identityFake) LookupThreePID(ctx context.Context, medium mxmodel.ThreePIDMedium, address string, locale string) (id.UserID, error) {
	if x.f.DiscoveryAPI != nil {
		return x.f.DiscoveryAPI.LookupThreePID(ctx, medium, address, locale)
	}
	return x.Identity.LookupThreePID(ctx, medium, address, locale)
}

func (x *identityFake) LookupThreePIDs(ctx context.Context, items []mxmodel.ThreePID, locale string) (map[mxmodel.ThreePID]id.UserID, error) {
	if x.f.DiscoveryAPI != nil {
		return x.f.DiscoveryAPI.LookupThreePIDs(ctx, items, locale)
	}
	return x.Identity.LookupThreePIDs(ctx, items, locale)
}

func (x *identityFake) RequestEmailValidation(ctx context.Context, email string) (*mxmodel.ThreePIDValidation, error) {
	if x.f.ThreePIDAPI != nil {
		return x.f.ThreePIDAPI.RequestEmailValidation(ctx, email)
	}
	return x.Identity.RequestEmailValidation(ctx, email)
}

func (x *identityFake) RequestIdentityEmailValidation(ctx context.Context, email string, locale string) (*mxmodel.ThreePIDValidation, error) {
	if x.f.DiscoveryAPI != nil {
		return x.f.DiscoveryAPI.RequestIdentityEmailValidation(ctx, email, locale)
	}
	return x.Identity.RequestIdentityEmailValidation(ctx, email, locale)
}

func (x *identityFake) RequestIdentityPhoneValidation(ctx context.Context, phone string, locale string) (*mxmodel.ThreePIDValidation, error) {
	if x.f.DiscoveryAPI != nil {
		return x.f.DiscoveryAPI.RequestIdentityPhoneValidation(ctx, phone, locale)
	}
	return x.Identity.RequestIdentityPhoneValidation(ctx, phone, locale)
}

func (x *identityFake) RequestPhoneValidation(ctx context.Context, phone string) (*mxmodel.ThreePIDValidation, error) {
	if x.f.ThreePIDAPI != nil {
		return x.f.ThreePIDAPI.RequestPhoneValidation(ctx, phone)
	}
	return x.Identity.RequestPhoneValidation(ctx, phone)
}

func (x *identityFake) SubmitIdentityPhoneCode(ctx context.Context, v *mxmodel.ThreePIDValidation, code string, locale string) error {
	if x.f.DiscoveryAPI != nil {
		return x.f.DiscoveryAPI.SubmitIdentityPhoneCode(ctx, v, code, locale)
	}
	return x.Identity.SubmitIdentityPhoneCode(ctx, v, code, locale)
}

func (x *identityFake) SubmitPhoneCode(ctx context.Context, v *mxmodel.ThreePIDValidation, code string) error {
	if x.f.ThreePIDAPI != nil {
		return x.f.ThreePIDAPI.SubmitPhoneCode(ctx, v, code)
	}
	return x.Identity.SubmitPhoneCode(ctx, v, code)
}

func (x *identityFake) ThreePIDs(ctx context.Context) ([]mxmodel.ThreePID, error) {
	if x.f.ThreePIDAPI != nil {
		return x.f.ThreePIDAPI.ThreePIDs(ctx)
	}
	return x.Identity.ThreePIDs(ctx)
}

func (x *identityFake) UnbindThreePID(ctx context.Context, p mxmodel.ThreePID) error {
	if x.f.DiscoveryAPI != nil {
		return x.f.DiscoveryAPI.UnbindThreePID(ctx, p)
	}
	return x.Identity.UnbindThreePID(ctx, p)
}

func (x *connectionFake) ConnState() (connstate.State, connstate.Problem) {
	if x.f.ConnAPI != nil {
		return x.f.ConnAPI.ConnState()
	}
	return x.Connection.ConnState()
}

func (x *connectionFake) NetStatus() mxmodel.NetStatus {
	if x.f.ConnAPI != nil {
		return x.f.ConnAPI.NetStatus()
	}
	return x.Connection.NetStatus()
}

func (x *connectionFake) RetryNow() {
	if x.f.ConnAPI != nil {
		x.f.ConnAPI.RetryNow()
		return
	}
	x.Connection.RetryNow()
}

func (x *connectionFake) SetNetworkOnline(online bool) {
	if x.f.ConnAPI != nil {
		x.f.ConnAPI.SetNetworkOnline(online)
		return
	}
	x.Connection.SetNetworkOnline(online)
}

func (x *connectionFake) WatchNet() func() {
	if x.f.ConnAPI != nil {
		return x.f.ConnAPI.WatchNet()
	}
	return x.Connection.WatchNet()
}
