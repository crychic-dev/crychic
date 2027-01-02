// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmedia"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/mxrich"
	"crychic/internal/state"
)

// withoutContext adapts an answer that does not need the context.
func withoutContext[A, R any](answer func(A) R) func(context.Context, A) R {
	if answer == nil {
		return nil
	}
	return func(_ context.Context, a A) R { return answer(a) }
}

// mediaFileAt answers MediaFile without reporting progress.
func mediaFileAt(file func(ctx context.Context, ref mxmedia.FileRef) (string, error)) func(context.Context, mxmedia.FileRef, func(downloaded, total int64)) (string, error) {
	return func(ctx context.Context, ref mxmedia.FileRef, _ func(downloaded, total int64)) (string, error) {
		return file(ctx, ref)
	}
}

func fakeInvite(a *App, invite func(ctx context.Context, roomID id.RoomID, target, locale string) error) {
	serviceFor(a).InviteTargetFn = func(ctx context.Context, roomID id.RoomID, target, locale string) (mxmodel.InviteHistoryNotice, error) {
		return "", invite(ctx, roomID, target, locale)
	}
}

func fakeReloadTimeline(a *App, reload func(context.Context, id.RoomID) error) {
	serviceFor(a).ReloadTimelineFn = func(ctx context.Context, roomID id.RoomID, _ string) error { return reload(ctx, roomID) }
}

func fakeReactionDetails(a *App, details func(roomID id.RoomID, eventID id.EventID, key string) mxmodel.ReactionDetails) {
	f := serviceFor(a)
	f.GetReactionDetailsFn = func(_ context.Context, roomID id.RoomID, eventID id.EventID, key string) mxmodel.ReactionDetails {
		return details(roomID, eventID, key)
	}
	f.GetStickerEventDetailsFn = func(_ context.Context, roomID id.RoomID, eventID id.EventID, mxc id.ContentURIString) mxmodel.ReactionDetails {
		return details(roomID, eventID, string(mxc))
	}
}

func fakePins(a *App, set func(ctx context.Context, roomID id.RoomID, eventID id.EventID, pin bool) error) {
	f := serviceFor(a)
	f.PinMessageFn = func(ctx context.Context, roomID id.RoomID, _ string, eventID id.EventID) error {
		return set(ctx, roomID, eventID, true)
	}
	f.UnpinMessageFn = func(ctx context.Context, roomID id.RoomID, _ string, eventID id.EventID) error {
		return set(ctx, roomID, eventID, false)
	}
}

func fakeJumpToDate(a *App, jump func(ctx context.Context, roomID id.RoomID, day time.Time) (id.EventID, error)) {
	serviceFor(a).JumpToDateFn = func(ctx context.Context, roomID id.RoomID, _ string, day time.Time) (id.EventID, error) {
		return jump(ctx, roomID, day)
	}
}

func fakeCanPoll(a *App, can func(id.RoomID) bool) {
	serviceFor(a).CanSendEventFn = func(_ context.Context, roomID id.RoomID, _ string) bool { return can(roomID) }
}

func fakeSendable(a *App, sendable func(ctx context.Context, roomID id.RoomID, evtTypes []string) bool) {
	serviceFor(a).CanSendEventFn = func(ctx context.Context, roomID id.RoomID, evtType string) bool {
		return sendable(ctx, roomID, []string{evtType})
	}
}

func fakeScheduleText(a *App, schedule func(ctx context.Context, roomID id.RoomID, text string, rel mxmodel.Relation, previews []*event.BeeperLinkPreview, at time.Time) error) {
	serviceFor(a).ScheduleTextFn = func(ctx context.Context, roomID id.RoomID, draft mxrich.Draft, rel mxmodel.Relation, _ bool, previews []*event.BeeperLinkPreview, at time.Time) error {
		return schedule(ctx, roomID, strings.TrimSpace(draft.MarkdownText()), rel, previews, at)
	}
}

func fakeScheduledAction(a *App, act func(ctx context.Context, action scheduledAction, roomID id.RoomID, delayID id.DelayID) error) {
	f := serviceFor(a)
	f.SendScheduledNowFn = func(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error {
		return act(ctx, scheduledSendNow, roomID, delayID)
	}
	f.CancelScheduledFn = func(ctx context.Context, roomID id.RoomID, delayID id.DelayID) error {
		return act(ctx, scheduledCancel, roomID, delayID)
	}
	f.DismissScheduledFn = func(ctx context.Context, roomID id.RoomID, delayID id.DelayID) {
		_ = act(ctx, scheduledDismiss, roomID, delayID)
	}
}

func fakeServerInfo(a *App, fetch func(ctx context.Context, serverName string) (mxmodel.ServerInfo, error)) {
	f := serviceFor(a)
	f.FetchServerInfoFn = func(ctx context.Context) (mxmodel.ServerInfo, error) { return fetch(ctx, "") }
	f.FetchRemoteServerInfoFn = fetch
}

// storedIdentityServer keeps the store in step with an identity server the
// account connects to, as the service does.
type storedIdentityServer struct {
	*fakeIdentityServerAPI
	a *App
}

func fakeIdentityServer(a *App, api *fakeIdentityServerAPI) {
	s := storedIdentityServer{api, a}
	serviceFor(a).IdentityAPI = s
	s.publish()
}

func (s storedIdentityServer) publish() {
	cfg := s.IdentityServerState()
	changed := false
	s.a.store.WithLock(func(st *state.Store) { changed, st.IdentityServer = st.IdentityServer != cfg, cfg })
	if changed {
		s.a.NotifyStateChanged()
	}
}

func (s storedIdentityServer) ConnectIdentityServer(ctx context.Context, rawURL, locale string) (string, error) {
	defer s.publish()
	return s.fakeIdentityServerAPI.ConnectIdentityServer(ctx, rawURL, locale)
}

func (s storedIdentityServer) AcceptIdentityTerms(ctx context.Context, baseURL string, urls []string) error {
	defer s.publish()
	return s.fakeIdentityServerAPI.AcceptIdentityTerms(ctx, baseURL, urls)
}

func (s storedIdentityServer) DisconnectIdentityServer(ctx context.Context) error {
	defer s.publish()
	return s.fakeIdentityServerAPI.DisconnectIdentityServer(ctx)
}

// roomSettingsFake answers what the room settings change. Nil fields keep the
// service's own answer.
type roomSettingsFake struct {
	setRoomName        func(ctx context.Context, roomID id.RoomID, name string) error
	setRoomTopic       func(ctx context.Context, roomID id.RoomID, topic mxrich.Draft) error
	setRoomBanner      func(id.RoomID, core.File) (id.ContentURIString, error)
	clearRoomBanner    func(id.RoomID) error
	setJoinRule        func(id.RoomID, event.JoinRule) error
	getPowerLevels     func(id.RoomID) mxmodel.RoomPowerLevelsSnapshot
	updatePowerLevels  func(ctx context.Context, roomID id.RoomID, patch mxmodel.RoomPowerLevelsPatch) error
	setPolicyServer    func(ctx context.Context, roomID id.RoomID, server string) (mxmodel.RoomPolicyServer, error)
	unsetPolicyServer  func(ctx context.Context, roomID id.RoomID) error
	setGuestAccess     func(ctx context.Context, roomID id.RoomID, access event.GuestAccess) error
	upgradeRoomVersion func(ctx context.Context, roomID id.RoomID, target id.RoomVersion) (id.RoomID, error)
}

func (h *roomSettingsFake) install(a *App) {
	f := serviceFor(a)
	f.SetRoomNameFn, f.SetRoomTopicFn = h.setRoomName, h.setRoomTopic
	f.ClearRoomBannerFn = withoutContext(h.clearRoomBanner)
	f.GetRoomPowerLevelsFn, f.UpdateRoomPowerLevelsFn = withoutContext(h.getPowerLevels), h.updatePowerLevels
	f.SetRoomPolicyServerFn, f.RemoveRoomPolicyServerFn = h.setPolicyServer, h.unsetPolicyServer
	f.SetRoomGuestAccessFn, f.UpgradeRoomVersionFn = h.setGuestAccess, h.upgradeRoomVersion
	if h.setRoomBanner != nil {
		f.SetRoomBannerFn = func(_ context.Context, roomID id.RoomID, path, name, mime string) (id.ContentURIString, error) {
			return h.setRoomBanner(roomID, core.File{Path: path, Name: name, MIME: mime})
		}
	}
	if h.setJoinRule != nil {
		f.SetRoomJoinRuleFn = func(_ context.Context, roomID id.RoomID, rule event.JoinRule) error {
			return h.setJoinRule(roomID, rule)
		}
	}
}

// roomProfileFake answers for the user's own profile in a room.
type roomProfileFake struct {
	getProfile     func(id.RoomID) mxmodel.OwnRoomProfile
	setDisplayName func(ctx context.Context, roomID id.RoomID, name string) error
	setAvatar      func(ctx context.Context, roomID id.RoomID, filePath, filename, mimeHint string) (id.ContentURIString, error)
	clearAvatar    func(ctx context.Context, roomID id.RoomID) error
	resetProfile   func(ctx context.Context, roomID id.RoomID) (mxmodel.OwnRoomProfile, error)
	pickFile       func(cb func([]core.File, error))
}

func (h *roomProfileFake) install(a *App) {
	a.pickFileFn = h.pickFile
	f := serviceFor(a)
	f.GetOwnRoomProfileFn = withoutContext(h.getProfile)
	f.SetOwnRoomDisplayNameFn, f.SetOwnRoomAvatarFn = h.setDisplayName, h.setAvatar
	f.ClearOwnRoomAvatarFn, f.ResetOwnRoomProfileFn = h.clearAvatar, h.resetProfile
	f.RefreshOwnAccountProfileFn = func(context.Context) (mxmodel.OwnRoomProfile, error) { return mxmodel.OwnRoomProfile{}, nil }
}

// knockFake answers for the requests to join a room.
type knockFake struct {
	requests func(roomID id.RoomID) []mxmodel.KnockRequest
	caps     func(roomID id.RoomID) mxmodel.RoomModerationCaps
	approve  func(ctx context.Context, roomID id.RoomID, userID id.UserID) error
	deny     func(ctx context.Context, roomID id.RoomID, userID id.UserID) error
}

func (h *knockFake) install(a *App) {
	f := serviceFor(a)
	f.GetKnockRequestsFn, f.GetRoomModerationCapsFn = withoutContext(h.requests), withoutContext(h.caps)
	f.KnockCountFn = func(roomID id.RoomID) int { return len(h.requests(roomID)) }
	f.AcceptKnockFn = func(ctx context.Context, roomID id.RoomID, userID id.UserID) (mxmodel.InviteHistoryNotice, error) {
		return "", h.approve(ctx, roomID, userID)
	}
	f.DenyKnockFn = h.deny
}

// thirdPartyInviteFake answers for the pending invites by email or phone.
type thirdPartyInviteFake struct {
	invites func(roomID id.RoomID) []mxmodel.ThirdPartyInvite
	caps    func(roomID id.RoomID) mxmodel.RoomModerationCaps
	revoke  func(ctx context.Context, roomID id.RoomID, token string) error
}

func (h *thirdPartyInviteFake) install(a *App) {
	f := serviceFor(a)
	f.ThirdPartyInvitesFn = withoutContext(h.invites)
	f.ThirdPartyInviteCountFn = func(roomID id.RoomID) int { return len(h.invites(roomID)) }
	f.GetRoomModerationCapsFn, f.RevokeThirdPartyInviteFn = withoutContext(h.caps), h.revoke
}
