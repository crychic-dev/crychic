// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
)

// AdminWhois lists userID's devices with where and when the homeserver last
// saw each, newest first. ok is false when the homeserver does not let the
// signed-in user look, which it allows server administrators.
func (s *Service) AdminWhois(ctx context.Context, userID id.UserID) (sessions []mxmodel.WhoisSession, ok bool, err error) {
	if s.client == nil || s.client.Client == nil {
		return nil, false, mxerr.ErrClientUnavailable
	}
	return adminWhois(ctx, s.client.Client, userID)
}

func adminWhois(ctx context.Context, cli *mautrix.Client, userID id.UserID) ([]mxmodel.WhoisSession, bool, error) {
	resp, err := cli.AdminWhoIs(ctx, userID)
	if err != nil {
		if mxerr.IsEndpointUnsupported(err) || errors.Is(err, mautrix.MForbidden) ||
			errors.Is(err, mautrix.MNotFound) || errors.Is(err, mautrix.MInvalidParam) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return whoisSessions(resp), true, nil
}

func whoisSessions(resp mautrix.RespWhoIs) []mxmodel.WhoisSession {
	out := make([]mxmodel.WhoisSession, 0, len(resp.Devices))
	for deviceID, dev := range resp.Devices {
		ws := mxmodel.WhoisSession{DeviceID: deviceID}
		for _, sess := range dev.Sessions {
			for _, conn := range sess.Connections {
				if seen := conn.LastSeen.Time; ws.LastSeen.IsZero() || seen.After(ws.LastSeen) {
					ws.IP, ws.LastSeen, ws.UserAgent = conn.IP, seen, conn.UserAgent
				}
			}
		}
		out = append(out, ws)
	}
	slices.SortFunc(out, func(a, b mxmodel.WhoisSession) int {
		return cmp.Or(b.LastSeen.Compare(a.LastSeen), cmp.Compare(a.DeviceID, b.DeviceID))
	})
	return out
}
