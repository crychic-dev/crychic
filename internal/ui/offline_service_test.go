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
	"crychic/internal/localsecurity"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/matrix/uia"
	"crychic/internal/mxrich"
	"crychic/internal/netproxy"
	"crychic/internal/state"
	"crychic/internal/voicemsg"
)

// offlineService is the service under a serviceFake when the test has no other.
// It keeps read positions and timelines in the store, as a service without an
// account does. Every request fails with mxerr.ErrClientUnavailable, and neither
// sending, pinning nor media is blocked. Loading older messages finds none, as a
// failure would be tried again.
type (
	offlineService    struct{ local backend.Service }
	offlineCalls      struct{ backend.Calls }
	offlineConnection struct{}
	offlineIdentity   struct{}
	offlinePresence   struct{}
	offlineRoomState  struct{}
	offlineTrust      struct{}
)

func (offlineService) AcceptInvite(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) AcceptKnock(context.Context, id.RoomID, id.UserID) (r0 mxmodel.InviteHistoryNotice, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) AccessToken() string { return "" }
func (offlineService) AccountManagement(context.Context) (*mxmodel.AccountManagement, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) AccountNotifySettings() (r0 mxmodel.AccountNotifySettings) { return r0 }
func (offlineService) ActiveSpace() id.RoomID                                    { return "" }
func (offlineService) AddNotifyKeyword(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) AddRoomAlias(context.Context, id.RoomID, id.RoomAlias, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) AddSpaceChild(context.Context, id.RoomID, id.RoomID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) AdminWhois(context.Context, id.UserID) ([]mxmodel.WhoisSession, bool, error) {
	return nil, false, mxerr.ErrClientUnavailable
}
func (s offlineService) AdvanceReadPosition(ctx context.Context, roomID id.RoomID, paneID string, msg *state.Message, atBottom bool) bool {
	return s.local.AdvanceReadPosition(ctx, roomID, paneID, msg, atBottom)
}
func (offlineService) ApplyNetworkProxy() {}
func (offlineService) BanUserWithOptions(context.Context, id.RoomID, id.UserID, string, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) CachedMutualRooms(id.UserID) (*mxmodel.MutualRoomsResult, bool) {
	return nil, false
}
func (offlineService) CachedUserProfile(id.UserID, id.RoomID) (r0 mxmodel.UserProfile, r1 bool) {
	return r0, false
}
func (offlineService) Calls() backend.Calls                                             { return offlineCalls{} }
func (offlineService) CanEditSpaceChildren(context.Context, id.RoomID) bool             { return false }
func (offlineService) CanImportImagePack(context.Context, id.RoomID) bool               { return false }
func (offlineService) CanPinMessages(context.Context, id.RoomID) bool                   { return true }
func (offlineService) CanRedactMessage(context.Context, id.RoomID, id.UserID) bool      { return false }
func (offlineService) CanRevokeSpaceMembers(context.Context, id.RoomID, id.RoomID) bool { return false }
func (offlineService) CanSendEvent(context.Context, id.RoomID, string) bool             { return true }
func (offlineService) CanSendMessages(context.Context, id.RoomID) bool                  { return true }
func (offlineService) CancelScheduled(context.Context, id.RoomID, id.DelayID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) CancelSending(context.Context, string) error { return mxerr.ErrClientUnavailable }
func (offlineService) ChangePassword(context.Context, string, bool, *uia.Auth) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) CheckSlashCommand(_ id.RoomID, _, text string, _ mxmodel.Relation) (bool, error) {
	if _, _, ok := mxmodel.ParseSlashCommand(text); ok {
		return true, mxerr.ErrClientUnavailable
	}
	return false, nil
}
func (offlineService) CheckUsernameAvailable(context.Context, string, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ClearAllHistory(context.Context) (int64, error) {
	return 0, mxerr.ErrClientUnavailable
}
func (offlineService) ClearCachedMediaKind(context.Context, mxmodel.CachedMediaKind) (int64, error) {
	return 0, mxerr.ErrClientUnavailable
}
func (s offlineService) ClearFocusedTimeline(roomID id.RoomID, paneID string) bool {
	return s.local.ClearFocusedTimeline(roomID, paneID)
}
func (offlineService) ClearMediaCache(context.Context) error { return mxerr.ErrClientUnavailable }
func (offlineService) ClearMediaMemoryCache()                {}
func (offlineService) ClearOwnAvatar(context.Context) error  { return mxerr.ErrClientUnavailable }
func (offlineService) ClearOwnBanner(context.Context) error  { return mxerr.ErrClientUnavailable }
func (offlineService) ClearOwnRoomAvatar(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ClearRoomAvatar(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ClearRoomBanner(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ClearRoomCachedMedia(context.Context, id.RoomID) (int64, error) {
	return 0, mxerr.ErrClientUnavailable
}
func (offlineService) ClearRoomHistory(context.Context, id.RoomID) (int64, error) {
	return 0, mxerr.ErrClientUnavailable
}
func (offlineService) ClearRoomView(string)                      {}
func (offlineService) CloseThread(id.RoomID, string, id.EventID) {}
func (offlineService) Conn() backend.Connection                  { return offlineConnection{} }
func (offlineService) CreateRoom(context.Context, mxmodel.CreateRoomOptions) (id.RoomID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) CreateVoiceFile() (*os.File, error) { return nil, mxerr.ErrClientUnavailable }
func (offlineService) DeactivateAccount(context.Context, bool, *uia.Auth) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) DeleteOwnDevices(context.Context, []id.DeviceID, *uia.Auth) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) DeleteRoomImagePack(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) DenyKnock(context.Context, id.RoomID, id.UserID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) DeviceNotificationsSilenced(context.Context) (bool, bool) { return false, false }
func (offlineService) DiscoverAndGetFlows(context.Context, string) (*mxmodel.LoginInfo, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) DiscoverImagePacks(context.Context) []mxmodel.DiscoverableImagePack { return nil }
func (offlineService) DismissScheduled(context.Context, id.RoomID, id.DelayID)            {}
func (offlineService) DownloadRoomImagePack(context.Context, id.RoomID, string, string, string, func(int64, int64)) (string, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) DropPushEndpoint(context.Context) error { return mxerr.ErrClientUnavailable }
func (offlineService) EditMediaCaption(context.Context, id.RoomID, id.EventID, mxrich.Draft, bool, []*event.BeeperLinkPreview) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) EditMessage(context.Context, id.RoomID, id.EventID, mxrich.Draft, bool, []*event.BeeperLinkPreview) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) EffectiveProxyRoute() (r0 netproxy.EffectiveRoute) { return r0 }
func (offlineService) EmailNotificationAddresses(context.Context) ([]string, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) EndPoll(context.Context, id.RoomID, id.EventID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) EnsureNFCDM(context.Context, id.UserID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) EnsureSpaceHierarchy(id.RoomID) {}
func (offlineService) ExecuteSlashCommand(context.Context, id.RoomID, string, string, mxmodel.Relation) (r0 mxmodel.CommandResult, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) FetchRemoteServerInfo(context.Context, string) (r0 mxmodel.ServerInfo, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) FetchServerInfo(context.Context) (r0 mxmodel.ServerInfo, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (s offlineService) FlushReadPositions() {
	s.local.FlushReadPositions()
}
func (offlineService) FlushRecentEmoji(context.Context) error      { return mxerr.ErrClientUnavailable }
func (offlineService) ForgetRoom(context.Context, id.RoomID) error { return mxerr.ErrClientUnavailable }
func (offlineService) ForwardMessages(context.Context, id.RoomID, id.RoomID, []id.EventID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) GenerateLoginToken(context.Context, *uia.Auth) (r0 mxmodel.LoginToken, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) GetAccountDataSource(context.Context) (*mxmodel.AccountDataSource, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) GetAccountModeration(context.Context, id.UserID) (r0 mxmodel.AccountModeration, r1 bool, r2 error) {
	return r0, false, mxerr.ErrClientUnavailable
}
func (offlineService) GetBannedMembers(context.Context, id.RoomID) []mxmodel.BannedMember { return nil }
func (offlineService) GetCustomEmojiPacks(context.Context, id.RoomID) []state.CustomEmojiPack {
	return nil
}
func (offlineService) GetKnockRequests(context.Context, id.RoomID) []mxmodel.KnockRequest { return nil }
func (offlineService) GetMemberPowerLevel(context.Context, id.RoomID, id.UserID) int      { return 0 }
func (offlineService) GetMessageSource(context.Context, id.RoomID, id.EventID) *mxmodel.MessageSource {
	return nil
}
func (offlineService) GetMutualRooms(context.Context, id.UserID) (*mxmodel.MutualRoomsResult, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) GetOwnBio(context.Context) (r0 mxmodel.UserBio, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) GetOwnDevices(context.Context) ([]mxmodel.OwnDeviceInfo, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) GetOwnPronouns(context.Context) (string, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) GetOwnRoomProfile(context.Context, id.RoomID) (r0 mxmodel.OwnRoomProfile) {
	return r0
}
func (offlineService) GetOwnTimeZone(context.Context) (string, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) GetReactionDetails(context.Context, id.RoomID, id.EventID, string) (r0 mxmodel.ReactionDetails) {
	return r0
}
func (offlineService) GetRoomAccountDataSource(context.Context, id.RoomID) (*mxmodel.AccountDataSource, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) GetRoomDetails(context.Context, id.RoomID) *mxmodel.RoomDetails { return nil }
func (offlineService) GetRoomDirectoryVisibility(context.Context, id.RoomID) (bool, error) {
	return false, mxerr.ErrClientUnavailable
}
func (offlineService) GetRoomEmotePacks(context.Context, id.RoomID) []mxmodel.RoomEmotePackStatus {
	return nil
}
func (offlineService) GetRoomImagePackItems(context.Context, id.RoomID, string) []state.CustomEmoji {
	return nil
}
func (offlineService) GetRoomModerationCaps(context.Context, id.RoomID) (r0 mxmodel.RoomModerationCaps) {
	return r0
}
func (offlineService) GetRoomPowerLevels(context.Context, id.RoomID) (r0 mxmodel.RoomPowerLevelsSnapshot) {
	return r0
}
func (offlineService) GetRoomSource(context.Context, id.RoomID) (*mxmodel.RoomSource, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) GetRoomSummary(context.Context, string, []string) (*state.SpaceChildRoom, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) GetStickerEventDetails(context.Context, id.RoomID, id.EventID, id.ContentURIString) (r0 mxmodel.ReactionDetails) {
	return r0
}
func (offlineService) GetStickerPacks(context.Context, id.RoomID) []state.CustomEmojiPack { return nil }
func (offlineService) GetUserBanner(context.Context, id.UserID) (id.ContentURIString, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) GetUserDetails(context.Context, id.UserID, id.RoomID) *mxmodel.UserDetails {
	return nil
}
func (offlineService) GetUserEncryptionInfo(context.Context, id.UserID) (*mxmodel.UserEncryptionInfo, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) GetUserProfile(context.Context, id.UserID, id.RoomID) (r0 mxmodel.UserProfile, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) GetUserProperties(context.Context, id.UserID) (string, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) HistoryCacheUsage(context.Context) (r0 mxmodel.HistoryCacheUsage, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) Identity() backend.Identity                  { return offlineIdentity{} }
func (offlineService) IgnoreUser(context.Context, id.UserID) error { return mxerr.ErrClientUnavailable }
func (offlineService) ImagePackDiscoveryRevision() uint64          { return 0 }
func (offlineService) ImagePackSubscriptions(context.Context) []mxmodel.ImagePackSubscription {
	return nil
}
func (offlineService) ImportImagePackWithProgress(context.Context, *mxmodel.ImagePackImport, func(mxmodel.ImagePackUploadProgress)) (r0 mxmodel.ImagePackImportResult, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) InviteTarget(context.Context, id.RoomID, string, string) (r0 mxmodel.InviteHistoryNotice, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) IsGuest() bool                                              { return false }
func (offlineService) IsImagePackWatched(context.Context, id.RoomID, string) bool { return false }
func (offlineService) IsMemberMuted(context.Context, id.RoomID, id.UserID) bool   { return false }
func (offlineService) IsRoomCreator(context.Context, id.RoomID, id.UserID) bool   { return false }
func (offlineService) IsRoomReplaced(context.Context, id.RoomID) bool             { return false }
func (offlineService) JoinRoom(context.Context, string, []string) (id.RoomID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) JumpToDate(context.Context, id.RoomID, string, time.Time) (id.EventID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) KickUserWithOptions(context.Context, id.RoomID, id.UserID, string, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) KnockRoom(context.Context, string, []string, string) (id.RoomID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) KnownUserBanner(id.UserID) (id.ContentURIString, bool) { return "", false }
func (offlineService) LeaveAndForgetRoom(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) LeaveRoom(context.Context, id.RoomID) error { return mxerr.ErrClientUnavailable }
func (offlineService) LinkPreviewForSend(context.Context, id.RoomID, string) (*event.BeeperLinkPreview, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) ListThreads(context.Context, id.RoomID, bool, string) (*mxmodel.ThreadListPage, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) LocalCredentialProtection() (r0 localsecurity.LocalCredentialProtection) {
	return r0
}
func (offlineService) LocalSecurityDetails(context.Context) (r0 mxmodel.LocalSecurityDetails) {
	return r0
}
func (offlineService) Login(context.Context, string, string, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) LoginBrowser(context.Context, *mxmodel.LoginInfo, func(acceptLang string) mxmodel.AuthCallbackCopy, mxmodel.AuthBrowser) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) LoginDeviceCode(context.Context, *mxmodel.LoginInfo, func(mxmodel.DeviceCode)) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) LoginWithToken(context.Context, *mxmodel.LoginInfo, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) Logout(context.Context) error    { return mxerr.ErrClientUnavailable }
func (offlineService) LogoutAll(context.Context) error { return mxerr.ErrClientUnavailable }
func (offlineService) LookupUser(context.Context, id.UserID) (r0 mxmodel.DirectoryUser, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) MarkSpaceRead(context.Context, id.RoomID) (r0 mxmodel.SpaceReadResult, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) MarkThreadFullyRead(context.Context, id.RoomID, id.EventID)        {}
func (offlineService) MarkThreadRead(context.Context, id.RoomID, id.EventID, id.EventID) {}
func (offlineService) MarkThreadsRead(context.Context, id.RoomID)                        {}
func (offlineService) Media() (r0 backend.Media)                                         { return r0 }
func (offlineService) MediaCacheUsage(context.Context) (r0 mxmodel.MediaCacheUsage, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) MediaMemoryStats() (r0 mxmedia.MemoryStats) { return r0 }
func (offlineService) MessageLink(roomID id.RoomID, eventID id.EventID, _ id.UserID) string {
	return roomID.EventURI(eventID).MatrixToURL()
}
func (offlineService) MoveSpaceChild(context.Context, id.RoomID, id.RoomID, int) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) MuteMember(context.Context, id.RoomID, id.UserID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) NFCLocalIdentity(context.Context) (r0 mxmodel.NFCLocalCard, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) OpenOrCreateDM(context.Context, id.UserID) (id.RoomID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) OpenThread(context.Context, id.RoomID, string, id.EventID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) OpenTimeline(_ context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
	return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Branch: mxmodel.TimelineLandBottom}
}
func (offlineService) PaginateFocusedNewer(context.Context, id.RoomID, string) error    { return nil }
func (offlineService) PaginateFocusedOlder(context.Context, id.RoomID, string) error    { return nil }
func (offlineService) PaginateOlder(context.Context, id.RoomID) error                   { return nil }
func (offlineService) PaginateThreadOlder(context.Context, id.RoomID, id.EventID) error { return nil }
func (offlineService) PeekURLPreview(string) *state.LinkPreview                         { return nil }
func (offlineService) PersonalImages(context.Context) []state.CustomEmoji               { return nil }
func (offlineService) PinMessage(context.Context, id.RoomID, string, id.EventID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) PrepareImagePackImport(context.Context, string, mxmodel.ImagePackImportTarget) (*mxmodel.ImagePackImport, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) Presence() backend.Presence { return offlinePresence{} }
func (offlineService) PreviewRoomEventContext(context.Context, id.RoomID, id.EventID) (*mxmodel.HistoryPreview, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) PreviewRoomHistory(context.Context, id.RoomID, string) (*mxmodel.HistoryPreview, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (s offlineService) PromoteFocusedToLive(roomID id.RoomID, paneID string, topID id.EventID) (switched bool, caughtUp bool) {
	return s.local.PromoteFocusedToLive(roomID, paneID, topID)
}
func (offlineService) RecordEmojiUse(...string) {}
func (offlineService) RedactMessage(context.Context, id.RoomID, id.EventID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RefreshOwnAccountProfile(context.Context) (r0 mxmodel.OwnRoomProfile, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) Register(context.Context, mxmodel.RegisterRequest) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RegisterBrowser(context.Context, *mxmodel.LoginInfo, func(acceptLang string) mxmodel.AuthCallbackCopy, mxmodel.AuthBrowser) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RegisterGuest(context.Context, string) error { return mxerr.ErrClientUnavailable }
func (offlineService) RejectInvite(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RejectInviteAndIgnoreInviter(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ReloadTimeline(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ReloginBrowser(context.Context, *mxmodel.LoginInfo, func(acceptLang string) mxmodel.AuthCallbackCopy, mxmodel.AuthBrowser) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ReloginInfo(context.Context) (*mxmodel.LoginInfo, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) ReloginPassword(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RemoveNotifyKeyword(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RemovePersonalImage(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RemoveRoomAlias(context.Context, id.RoomID, id.RoomAlias) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RemoveRoomPolicyServer(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RemoveSpaceChild(context.Context, id.RoomID, id.RoomID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RenameOwnDevice(context.Context, id.DeviceID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ReorderTopLevelSpace(context.Context, id.RoomID, int) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ReportEvent(context.Context, id.RoomID, id.EventID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ReportRoom(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ReportUser(context.Context, id.UserID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ResendMessage(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ResetOwnRoomProfile(context.Context, id.RoomID) (r0 mxmodel.OwnRoomProfile, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) ResetUserMasterKeyTOFU(context.Context, id.UserID, string) (*mxmodel.UserEncryptionInfo, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) Resumed()                          {}
func (offlineService) RevealMedia(id.RoomID, id.EventID) {}
func (offlineService) RevokeThirdPartyInvite(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) RoomHistorySharing(id.RoomID) (r0 mxmodel.HistorySharing)  { return r0 }
func (offlineService) RoomJoinRule(id.RoomID) (r0 event.JoinRule)                { return r0 }
func (offlineService) RoomLink(roomID id.RoomID) string                          { return roomID.URI().MatrixToURL() }
func (offlineService) RoomListProgress() (int, int, bool)                        { return 0, 0, false }
func (offlineService) RoomMediaPreview(id.RoomID) (r0 state.MediaPreviewConfig)  { return r0 }
func (offlineService) RoomMembership(id.RoomID, id.UserID) (r0 event.Membership) { return r0 }
func (offlineService) RoomState() backend.RoomState                              { return offlineRoomState{} }
func (offlineService) SavePersonalImage(context.Context, string, id.ContentURIString, []string, map[string]any, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SavePersonalImageFile(context.Context, string, string, string, string, []string, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ScheduleText(context.Context, id.RoomID, mxrich.Draft, mxmodel.Relation, bool, []*event.BeeperLinkPreview, time.Time) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SearchDirectoryPage(context.Context, string, []string, mxmodel.DirectoryNetworkFilter, mxmodel.DirectoryPage) (r0 mxmodel.DirectoryPage, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) SearchDirectoryUsers(context.Context, string) ([]mxmodel.DirectoryUser, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) SearchLocal(context.Context, string, []id.RoomID, id.UserID, mxmodel.SearchOrder, string) (*mxmodel.SearchPage, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) SearchServer(context.Context, string, []id.RoomID, id.UserID, mxmodel.SearchOrder, string) (*mxmodel.SearchPage, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) SendGallery(context.Context, id.RoomID, mxmodel.Gallery) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SendMedia(context.Context, id.RoomID, *mxmedia.UploadedMedia, mxrich.Draft, bool, mxmodel.Relation) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SendPoll(context.Context, id.RoomID, mxmodel.PollDraft, mxmodel.Relation) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SendScheduledNow(context.Context, id.RoomID, id.DelayID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SendSticker(context.Context, id.RoomID, state.CustomEmoji, *mxmodel.ImageSourcePackRef, mxmodel.Relation) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SendText(context.Context, id.RoomID, mxrich.Draft, mxmodel.Relation, bool, []*event.BeeperLinkPreview) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) ServerCapabilities() (r0 mxmodel.ServerCapabilities) { return r0 }
func (offlineService) SessionEnded() bool                                  { return false }
func (offlineService) SetAccountLocked(context.Context, id.UserID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetAccountNotifySettings(context.Context, mxmodel.AccountNotifySettings) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetAccountSuspended(context.Context, id.UserID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetActiveSpace(id.RoomID)                    {}
func (offlineService) SetBlockInvites(context.Context, bool) error { return mxerr.ErrClientUnavailable }
func (offlineService) SetDeviceNotificationsSilenced(context.Context, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetEmailNotifications(context.Context, string, bool, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetHistoryMaxAge(time.Duration) {}
func (offlineService) SetInviteAvatars(context.Context, state.MediaPreviewValue) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetKeepSentMedia(bool)             {}
func (offlineService) SetMediaCacheMaxAge(time.Duration) {}
func (offlineService) SetMediaCacheMaxBytes(int64)       {}
func (offlineService) SetMediaMemoryLimits(int, int64)   {}
func (offlineService) SetMediaPreviews(context.Context, state.MediaPreviewValue) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetMemberPowerLevel(context.Context, id.RoomID, id.UserID, int) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetNameDisambiguation(bool) {}
func (offlineService) SetOwnAvatar(context.Context, string, string, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetOwnBanner(context.Context, string, string, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetOwnBio(context.Context, mxrich.Draft) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetOwnDisplayName(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetOwnPronouns(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetOwnRoomAvatar(context.Context, id.RoomID, string, string, string) (id.ContentURIString, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) SetOwnRoomDisplayName(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetOwnTimeZone(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetPreviewFilters(bool, bool) {}
func (offlineService) SetRoomAvatar(context.Context, id.RoomID, string, string, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomBanner(context.Context, id.RoomID, string, string, string) (id.ContentURIString, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomCanonicalAlias(context.Context, id.RoomID, id.RoomAlias) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomDirectoryVisibility(context.Context, id.RoomID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomFavourite(context.Context, id.RoomID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomGuestAccess(context.Context, id.RoomID, event.GuestAccess) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomJoinRule(context.Context, id.RoomID, event.JoinRule) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomLowPriority(context.Context, id.RoomID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomMarkedUnread(context.Context, id.RoomID, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomMediaPreviews(context.Context, id.RoomID, state.MediaPreviewValue) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomName(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomNotifyLevel(context.Context, id.RoomID, state.RoomNotifyLevel) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomPackWatched(context.Context, id.RoomID, string, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomPolicyServer(context.Context, id.RoomID, string) (r0 mxmodel.RoomPolicyServer, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomTag(context.Context, id.RoomID, event.RoomTag, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomTopic(context.Context, id.RoomID, mxrich.Draft) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SetRoomView(mxmodel.RoomView) {}
func (s offlineService) SetScrollAnchor(roomID id.RoomID, paneID string, anchorID id.EventID, offset float32, immediate bool) bool {
	return s.local.SetScrollAnchor(roomID, paneID, anchorID, offset, immediate)
}
func (offlineService) ShouldShowInviteAvatars() bool              { return true }
func (offlineService) ShouldShowMedia(id.RoomID, id.EventID) bool { return true }
func (offlineService) SubscribeToDiscoveredPack(context.Context, id.RoomID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SubscribeToRoomPack(context.Context, mxmodel.ImageSourcePackRef) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) SubscribeURLPreview(string, func()) func() { return func() {} }
func (offlineService) SupportsThreadList() bool                  { return false }
func (offlineService) ThreadRootOf(context.Context, id.RoomID, id.EventID) (id.EventID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) ToggleReaction(context.Context, id.RoomID, string, id.EventID, id.EventID, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) Trust() backend.Trust                 { return offlineTrust{} }
func (offlineService) UIAPageURL(*uia.RequiredError) string { return "" }
func (offlineService) URLPreview(context.Context, id.RoomID, string) (*state.LinkPreview, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) URLPreviewRetryAfter(string) (time.Duration, bool) { return 0, false }
func (offlineService) URLPreviewRetryGeneration() uint64                 { return 0 }
func (offlineService) URLPreviewsAllowed(id.RoomID) bool                 { return false }
func (offlineService) UnbanUser(context.Context, id.RoomID, id.UserID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) UnignoreUser(context.Context, id.UserID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) UnmuteMember(context.Context, id.RoomID, id.UserID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) UnpinMessage(context.Context, id.RoomID, string, id.EventID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) UpdateRoomPowerLevels(context.Context, id.RoomID, mxmodel.RoomPowerLevelsPatch) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) UpgradeGuest(context.Context, mxmodel.RegisterRequest) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) UpgradeRoomVersion(context.Context, id.RoomID, id.RoomVersion) (id.RoomID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineService) UploadMedia(context.Context, id.RoomID, string, string, string, func(mxmedia.UploadProgress)) (*mxmedia.UploadedMedia, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) UploadVoice(context.Context, id.RoomID, string, voicemsg.Result, func(mxmedia.UploadProgress)) (*mxmedia.UploadedMedia, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineService) VerificationPeerName(state.Verification) string { return "" }
func (offlineService) Verify(context.Context, string) error           { return mxerr.ErrClientUnavailable }
func (offlineService) VerifyUser(context.Context, id.UserID) error    { return mxerr.ErrClientUnavailable }
func (offlineService) VerifyUserByNFC(context.Context, id.UserID, id.DeviceID, [32]byte, [32]byte) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) VotePoll(context.Context, id.RoomID, id.EventID, []string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineService) WarmRoomBackground(context.Context, id.RoomID) {}
func (offlineService) WithdrawKnock(context.Context, id.RoomID) error {
	return mxerr.ErrClientUnavailable
}

func (offlineCalls) CallKeys(context.Context, id.RoomID) []mxmodel.CallKey { return nil }
func (offlineCalls) CallMembers(id.RoomID) []mxmodel.CallMember            { return nil }
func (offlineCalls) DeclineCall(context.Context, id.RoomID, id.EventID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineCalls) JoinCall(context.Context, id.RoomID, mxmodel.CallRoute) (r0 backend.CallMembership, r1 error) {
	return r0, mxerr.ErrClientUnavailable
}
func (offlineCalls) MemberDisplayName(id.RoomID, id.UserID) string { return "" }
func (offlineCalls) RTCSupport() (r0 mxmodel.RTCSupport)           { return r0 }
func (offlineCalls) RoomDMUser(id.RoomID) id.UserID                { return "" }
func (offlineCalls) RoomIsEncrypted(id.RoomID) bool                { return false }
func (offlineCalls) SelfUserID() id.UserID                         { return "" }
func (offlineCalls) SetCallObserver(mxmodel.CallObserver)          {}
func (offlineCalls) SetMeshHandler(mxmodel.MeshHandler)            {}

func (offlineConnection) ConnState() (r0 connstate.State, r1 connstate.Problem) { return r0, r1 }
func (offlineConnection) HomeserverConnectionStatus(string) mxmodel.HomeserverTLSStatus {
	return mxmodel.HomeserverTLSUnconfirmed
}
func (offlineConnection) NetStatus() (r0 mxmodel.NetStatus) { return r0 }
func (offlineConnection) RetryNow()                         {}
func (offlineConnection) SetNetworkOnline(bool)             {}
func (offlineConnection) WatchNet() func()                  { return func() {} }

func (offlineIdentity) AcceptIdentityTerms(context.Context, string, []string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineIdentity) AddThreePID(context.Context, *mxmodel.ThreePIDValidation, *uia.Auth) error {
	return mxerr.ErrClientUnavailable
}
func (offlineIdentity) BindThreePID(context.Context, *mxmodel.ThreePIDValidation, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineIdentity) ConnectIdentityServer(context.Context, string, string) (string, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineIdentity) DeleteThreePID(context.Context, mxmodel.ThreePID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineIdentity) DisconnectIdentityServer(context.Context) error {
	return mxerr.ErrClientUnavailable
}
func (offlineIdentity) IdentityServerState() (r0 state.IdentityServerState) { return r0 }
func (offlineIdentity) LookupThreePID(context.Context, mxmodel.ThreePIDMedium, string, string) (id.UserID, error) {
	return "", mxerr.ErrClientUnavailable
}
func (offlineIdentity) LookupThreePIDs(context.Context, []mxmodel.ThreePID, string) (map[mxmodel.ThreePID]id.UserID, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineIdentity) RequestEmailValidation(context.Context, string) (*mxmodel.ThreePIDValidation, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineIdentity) RequestIdentityEmailValidation(context.Context, string, string) (*mxmodel.ThreePIDValidation, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineIdentity) RequestIdentityPhoneValidation(context.Context, string, string) (*mxmodel.ThreePIDValidation, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineIdentity) RequestPhoneValidation(context.Context, string) (*mxmodel.ThreePIDValidation, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineIdentity) SubmitIdentityPhoneCode(context.Context, *mxmodel.ThreePIDValidation, string, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineIdentity) SubmitPhoneCode(context.Context, *mxmodel.ThreePIDValidation, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineIdentity) ThreePIDs(context.Context) ([]mxmodel.ThreePID, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineIdentity) UnbindThreePID(context.Context, mxmodel.ThreePID) error {
	return mxerr.ErrClientUnavailable
}

func (offlinePresence) FetchUser(context.Context, id.UserID) {}
func (offlinePresence) SetIdle(bool)                         {}
func (offlinePresence) SetStatusMessage(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlinePresence) SetTypingSource(context.Context, id.RoomID, mxmodel.TypingSource, bool) {}

func (offlineRoomState) BotCommands(id.RoomID) []mxmodel.BotCommand { return nil }
func (offlineRoomState) KnockCount(id.RoomID) int                   { return 0 }
func (offlineRoomState) ThirdPartyInviteCount(id.RoomID) int        { return 0 }
func (offlineRoomState) ThirdPartyInvites(context.Context, id.RoomID) []mxmodel.ThirdPartyInvite {
	return nil
}

func (offlineTrust) AcceptVerification(context.Context) error { return mxerr.ErrClientUnavailable }
func (offlineTrust) CanAnswerRequest(id.EventID) bool         { return false }
func (offlineTrust) CanChangeRecoveryKey() bool               { return false }
func (offlineTrust) CancelVerification(context.Context, bool) error {
	return mxerr.ErrClientUnavailable
}
func (offlineTrust) ChangeRecoveryKey(context.Context, string) error {
	return mxerr.ErrClientUnavailable
}
func (offlineTrust) ConfirmQRScan(context.Context) error       { return mxerr.ErrClientUnavailable }
func (offlineTrust) ConfirmVerification(context.Context) error { return mxerr.ErrClientUnavailable }
func (offlineTrust) DiscardRecovery(string)                    {}
func (offlineTrust) DismissVerification()                      {}
func (offlineTrust) ExportRoomKeys(context.Context, string) ([]byte, error) {
	return nil, mxerr.ErrClientUnavailable
}
func (offlineTrust) ImportRoomKeys(context.Context, string, []byte) (int, int, error) {
	return 0, 0, mxerr.ErrClientUnavailable
}
func (offlineTrust) OpenRequest(context.Context, id.EventID) error { return mxerr.ErrClientUnavailable }
func (offlineTrust) PrepareEncryptionReset() (string, error)       { return "", mxerr.ErrClientUnavailable }
func (offlineTrust) PrepareRecoveryKey() (string, error)           { return "", mxerr.ErrClientUnavailable }
func (offlineTrust) RerequestSession(context.Context, id.RoomID, id.SessionID, id.UserID) error {
	return mxerr.ErrClientUnavailable
}
func (offlineTrust) ResetEncryption(context.Context, string, *uia.Auth) error {
	return mxerr.ErrClientUnavailable
}
func (offlineTrust) ScanQRCode(context.Context, []byte) error     { return mxerr.ErrClientUnavailable }
func (offlineTrust) StartEmojiVerification(context.Context) error { return mxerr.ErrClientUnavailable }
func (offlineTrust) StartSelfVerification(context.Context) error  { return mxerr.ErrClientUnavailable }
