// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"crychic/internal/hicli"
	"crychic/internal/hicli/jsoncmd"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/roomstate"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

// GetRoomModerationCaps returns the current user's moderation capabilities in roomID.
func (s *Service) GetRoomModerationCaps(ctx context.Context, roomID id.RoomID) mxmodel.RoomModerationCaps {
	if roomID == "" {
		return mxmodel.RoomModerationCaps{}
	}
	selfID := s.selfUserID()
	if selfID == "" {
		return mxmodel.RoomModerationCaps{}
	}
	pl := s.roomState.PowerLevels(ctx, roomID)
	if pl == nil {
		// No power levels event cached yet: default Matrix spec values.
		return mxmodel.RoomModerationCaps{
			InviteLevel:           0,
			KickLevel:             50,
			BanLevel:              50,
			PowerLevelsEventLevel: 50,
		}
	}
	own := pl.GetUserLevel(selfID)
	ownIsCreator := roomstate.IsCreator(pl, selfID)
	inviteLvl := pl.Invite()
	kickLvl := pl.Kick()
	banLvl := pl.Ban()
	plLvl := pl.GetEventLevel(event.StatePowerLevels)
	return mxmodel.RoomModerationCaps{
		OwnPowerLevel:         own,
		OwnIsCreator:          ownIsCreator,
		SendThreshold:         roomstate.SendLevel(pl, s.isRoomEncrypted(ctx, roomID)),
		InviteLevel:           inviteLvl,
		KickLevel:             kickLvl,
		BanLevel:              banLvl,
		PowerLevelsEventLevel: plLvl,
		CanInvite:             ownIsCreator || own >= inviteLvl,
		CanKick:               ownIsCreator || own >= kickLvl,
		CanBan:                ownIsCreator || own >= banLvl,
		CanChangePowerLevels:  ownIsCreator || own >= plLvl,
		CanNotifyRoom:         ownIsCreator || own >= pl.Notifications.Room(),
		CanRedactMembers:      ownIsCreator || own >= hicli.MemberRedactionLevel(pl),
	}
}

// GetMemberPowerLevel returns userID's power level in roomID.
func (s *Service) GetMemberPowerLevel(ctx context.Context, roomID id.RoomID, userID id.UserID) int {
	if roomID == "" || userID == "" {
		return 0
	}
	pl := s.roomState.PowerLevels(ctx, roomID)
	if pl == nil {
		return 0
	}
	return pl.GetUserLevel(userID)
}

type InviteHistoryNotice string

const (
	HistoryNoEligibleDevices = InviteHistoryNotice(jsoncmd.HistoryNoEligibleDevices)
	HistoryShareFailed       = InviteHistoryNotice(jsoncmd.HistoryShareFailed)
)

// InviteUser invites userID into roomID.
func (s *Service) InviteUser(ctx context.Context, roomID id.RoomID, userID id.UserID) (InviteHistoryNotice, error) {
	if s.client == nil || s.client.Client == nil || roomID == "" {
		return "", mxerr.ErrClientUnavailable
	}
	uid := id.UserID(strings.TrimSpace(string(userID)))
	if !strings.HasPrefix(string(uid), "@") || !strings.Contains(string(uid), ":") {
		return "", fmt.Errorf("enter a full Matrix ID (e.g. @user:example.org)")
	}
	return s.setMembership(ctx, jsoncmd.SetMembershipParams{Action: "invite", RoomID: roomID, UserID: uid})
}

func (s *Service) setMembership(ctx context.Context, params jsoncmd.SetMembershipParams) (InviteHistoryNotice, error) {
	if s.client == nil || s.client.API == nil || s.client.Client == nil || params.RoomID == "" || params.UserID == "" {
		return "", mxerr.ErrClientUnavailable
	}
	params.Reason = strings.TrimSpace(params.Reason)
	notice, err := s.client.API.SetMembership(ctx, &params)
	if params.Action == "invite" {
		err = classifyInviteError(err)
	}
	return InviteHistoryNotice(notice), err
}

// KickUser removes userID from roomID with an optional reason.
func (s *Service) KickUser(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string) error {
	return s.KickUserWithOptions(ctx, roomID, userID, reason, false)
}

// KickUserWithOptions can also ask servers and clients to redact what the user
// sent since joining (MSC4293).
func (s *Service) KickUserWithOptions(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error {
	_, err := s.setMembership(ctx, jsoncmd.SetMembershipParams{
		Action: "kick", RoomID: roomID, UserID: userID, Reason: reason,
		MSC4293RedactEvents: redactEvents,
	})
	return err
}

// BanUser bans userID from roomID with an optional reason.
func (s *Service) BanUser(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string) error {
	return s.BanUserWithOptions(ctx, roomID, userID, reason, false)
}

// BanUserWithOptions can also ask servers and clients to redact what the user
// sent since joining (MSC4293).
func (s *Service) BanUserWithOptions(ctx context.Context, roomID id.RoomID, userID id.UserID, reason string, redactEvents bool) error {
	_, err := s.setMembership(ctx, jsoncmd.SetMembershipParams{
		Action: "ban", RoomID: roomID, UserID: userID, Reason: reason,
		MSC4293RedactEvents: redactEvents,
	})
	return err
}

// UnbanUser unbans userID from roomID.
func (s *Service) UnbanUser(ctx context.Context, roomID id.RoomID, userID id.UserID) error {
	_, err := s.setMembership(ctx, jsoncmd.SetMembershipParams{Action: "unban", RoomID: roomID, UserID: userID})
	return err
}

// GetBannedMembers returns all users currently banned in roomID from local state.
func (s *Service) GetBannedMembers(ctx context.Context, roomID id.RoomID) []mxmodel.BannedMember {
	if s.client == nil || s.client.DB == nil || roomID == "" {
		return nil
	}
	evts, err := s.client.DB.CurrentState.GetMembers(ctx, roomID)
	if err != nil {
		return nil
	}
	var out []mxmodel.BannedMember
	for _, evt := range evts {
		if evt == nil || evt.StateKey == nil || *evt.StateKey == "" || len(evt.Content) == 0 {
			continue
		}
		var mc event.MemberEventContent
		if err := json.Unmarshal(evt.Content, &mc); err != nil {
			continue
		}
		if mc.Membership != event.MembershipBan {
			continue
		}
		uid := id.UserID(*evt.StateKey)
		name := mc.Displayname
		if name == "" {
			name = string(uid)
		}
		out = append(out, mxmodel.BannedMember{
			UserID:      uid,
			DisplayName: name,
			Abbr:        state.AbbrFor(name),
			AvatarMXC:   mc.AvatarURL,
			ColorIndex:  state.ColorIndexFor(string(uid)),
			Reason:      mc.Reason,
		})
	}
	slices.SortFunc(out, func(a, b mxmodel.BannedMember) int {
		return strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
	})
	return out
}
