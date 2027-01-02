// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package calls

import (
	"context"

	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/matrix/rtcwire"
)

var _ backend.Calls = (*Calls)(nil)

// callMembership is a CallSession as the media of the call sees it.
type callMembership struct {
	s *Calls
	c *CallSession
}

// JoinCall is BeginCallWithRoute for the media of the call.
func (s *Calls) JoinCall(ctx context.Context, roomID id.RoomID, route mxmodel.CallRoute) (backend.CallMembership, error) {
	c, err := s.BeginCallWithRoute(ctx, roomID, route)
	if err != nil {
		return nil, err
	}
	return callMembership{s, c}, nil
}

func (m callMembership) Call() *mxmodel.JoinedCall { return &m.c.JoinedCall }

func (m callMembership) Announce(ctx context.Context) error { return m.c.Announce(ctx) }

func (m callMembership) SetVideoIntent(ctx context.Context, on bool) error {
	return m.c.SetVideoIntent(ctx, on)
}

func (m callMembership) Leave(ctx context.Context, code string) error {
	return m.s.LeaveCall(ctx, m.c, code)
}

func (m callMembership) Invite(ctx context.Context) error { return m.s.InviteToCall(ctx, m.c) }

func (m callMembership) WithdrawInvite(ctx context.Context) error {
	return m.s.WithdrawCallInvite(ctx, m.c)
}

func (m callMembership) Token(ctx context.Context, sfu mxmodel.CallSFU) (string, error) {
	return m.s.CallToken(ctx, m.c, sfu)
}

func (m callMembership) SendKey(ctx context.Context, key []byte, index int) error {
	return m.s.SendCallKey(ctx, m.c, key, index)
}

func (m callMembership) MeshPeer(ctx context.Context, memberID string) (mxmodel.MeshPeer, error) {
	return m.s.MeshPeerFor(ctx, m.c, memberID)
}

func (m callMembership) SendMesh(ctx context.Context, peer mxmodel.MeshPeer, kind rtcwire.MeshKind, msg rtcwire.MeshMessage) error {
	return m.s.SendMesh(ctx, m.c, peer, kind, msg)
}
