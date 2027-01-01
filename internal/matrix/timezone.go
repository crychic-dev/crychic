// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/msc"

	"context"
	"net/http"
	_ "time/tzdata"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

func extractTimeZoneFromProfile(resp *mautrix.RespUserProfile) string {
	if resp == nil || resp.Extra == nil {
		return ""
	}
	raw, ok := resp.Extra[msc.ProfileTimeZone.ReadForm()].(string)
	if !ok {
		return ""
	}
	if _, valid := mxmodel.ParseTimeZone(raw); !valid {
		return ""
	}
	return raw
}

// classifyTimeZoneError maps a homeserver that does not implement MSC4133 /
// Matrix v1.16 profile fields to ErrTimeZoneUnsupported, while letting other
// homeserver errors (such as M_FORBIDDEN or M_LIMIT_EXCEEDED) pass through.
func classifyTimeZoneError(err error) error {
	if err == nil {
		return nil
	}
	if mxerr.IsEndpointUnsupported(err, http.StatusMethodNotAllowed) {
		return mxmodel.ErrTimeZoneUnsupported
	}
	return err
}

func (s *Service) cachedUserTimeZone(userID id.UserID) (string, bool) {
	if tz := s.cachedProfile(userID).timeZone; tz != nil {
		return *tz, true
	}
	return "", false
}

// GetUserTimeZone returns the user's validated m.tz, or "" if absent or invalid.
func (s *Service) GetUserTimeZone(ctx context.Context, userID id.UserID) (string, error) {
	if tz, ok := s.cachedUserTimeZone(userID); ok {
		return tz, nil
	}
	return s.fetchUserTimeZone(ctx, userID)
}

func (s *Service) fetchUserTimeZone(ctx context.Context, userID id.UserID) (string, error) {
	profile, err := s.fetchProfile(ctx, userID)
	if err != nil {
		return "", err
	}
	return *profile.timeZone, nil
}

func (s *Service) ownUserID() id.UserID {
	if s == nil {
		return ""
	}
	if s.store != nil {
		if uid := s.selfUserID(); uid != "" {
			return uid
		}
	}
	if s.client != nil && s.client.Client != nil {
		return s.client.Client.UserID
	}
	return ""
}
