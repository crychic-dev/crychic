// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"net/http"
	"strings"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/identity"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

func (s *Service) InviteByEmail(ctx context.Context, roomID id.RoomID, email, locale string) error {
	if s.client == nil || s.client.Client == nil || roomID == "" {
		return mxerr.ErrClientUnavailable
	}
	addr, ok := mxmodel.NormalizeEmailAddress(email)
	if !ok {
		return mxmodel.ErrInvalidEmail
	}
	_, host, token, err := s.identity.Ready(ctx, locale)
	if err != nil {
		return err
	}
	body := map[string]string{
		"id_server":       host,
		"id_access_token": token,
		"medium":          string(mxmodel.ThreePIDEmail),
		"address":         addr,
	}
	_, err = s.client.Client.MakeRequest(ctx, http.MethodPost, s.client.Client.BuildClientURL("v3", "rooms", roomID, "invite"), body, nil)
	if err != nil {
		err = classifyInviteError(err)
		return identity.ThreePIDError(err)
	}
	return nil
}

func (s *Service) InviteTarget(ctx context.Context, roomID id.RoomID, target, locale string) (mxmodel.InviteHistoryNotice, error) {
	target = strings.TrimSpace(target)
	if mxmodel.LooksLikeEmail(target) {
		return "", s.InviteByEmail(ctx, roomID, target, locale)
	}
	return s.InviteUser(ctx, roomID, id.UserID(target))
}

func (s *Service) RevokeThirdPartyInvite(ctx context.Context, roomID id.RoomID, token string) error {
	if s.client == nil || s.client.Client == nil || roomID == "" || strings.TrimSpace(token) == "" {
		return mxerr.ErrClientUnavailable
	}
	_, err := s.client.Client.SendStateEvent(ctx, roomID, event.StateThirdPartyInvite, token, map[string]any{})
	if err != nil {
		return err
	}
	s.roomState.DropThirdPartyInvite(roomID, token)
	s.notify()
	return nil
}
