// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// JumpToDate opens a focused timeline at the first rendered message on or
// after local midnight of day (in day's location). When the room has nothing
// after that moment, it lands on the last message before the end of that day
// instead, so a day newer than the room's history still reaches its newest
// message. Returns the event ID the timeline is focused on.
func (s *Service) JumpToDate(ctx context.Context, roomID id.RoomID, day time.Time) (id.EventID, error) {
	origin, err := s.focusOrigin(roomID)
	if err != nil {
		return "", err
	}
	p, err := origin.account.PrepareDate(ctx, origin.view, origin.stream, day)
	if err != nil {
		return "", err
	}
	event, _ := p.Install()
	if event == "" {
		return "", context.Canceled
	}
	p.Publish(origin.account.ctx)
	return event, nil
}

// PrepareDate uses calendar boundaries in the selected location. The next
// local midnight need not be 24 hours from the first.
func (a *SignIn) PrepareDate(ctx context.Context, view *state.TimelineView, stream state.TimelineStream, day time.Time) (*PreparedFocus, error) {
	origin := historyOrigin{a, view, stream}
	p, err := origin.prepare(ctx, "", focusDay, day)
	if errors.Is(err, errFocusTargetNotRendered) {
		return nil, ErrJumpDateNoMessages
	}
	return p, err
}

func (o historyOrigin) atDay(ctx context.Context, day time.Time) (id.EventID, error) {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	target, err := o.account.timestampToEvent(ctx, o.stream.Room, start, mautrix.DirectionForward)
	if errors.Is(err, ErrJumpDateNoMessages) {
		if ctx.Err() != nil || !o.current() {
			return "", context.Canceled
		}
		return o.account.timestampToEvent(ctx, o.stream.Room, start.AddDate(0, 0, 1).Add(-time.Millisecond), mautrix.DirectionBackward)
	}
	return target, err
}

func (a *SignIn) timestampToEvent(ctx context.Context, roomID id.RoomID, ts time.Time, dir mautrix.Direction) (id.EventID, error) {
	resp, err := a.client.TimestampToEvent(ctx, roomID, ts, dir)
	if err != nil {
		return "", classifyJumpDateError(err)
	}
	if resp == nil || resp.EventID == "" {
		return "", ErrJumpDateNoMessages
	}
	return resp.EventID, nil
}

// classifyJumpDateError separates M_NOT_FOUND (no event in that direction)
// from an endpoint the homeserver does not implement (M_UNRECOGNIZED or a
// bare 404). Other homeserver errors pass through.
func classifyJumpDateError(err error) error {
	switch {
	case errors.Is(err, mautrix.MNotFound):
		return ErrJumpDateNoMessages
	case isEndpointUnsupported(err):
		return ErrJumpDateUnsupported
	}
	return err
}
