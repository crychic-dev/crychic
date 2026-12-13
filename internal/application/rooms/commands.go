// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package rooms checks the current authority for room actions before dispatch.
package rooms

import (
	"slices"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

type Verb uint8

const (
	Inspect Verb = iota
	SetFavorite
	SetLowPriority
	MarkUnread
	ChooseNotifications
	CopyAddress
	CopyIdentifier
	Report
	Leave
)

type Command struct {
	Room   id.RoomID
	Verb   Verb
	Enable bool
}

func (cmd Command) Allowed(store *state.Store, space bool) bool {
	var allowed bool
	store.WithRLock(func(s *state.Store) {
		r := s.Rooms[cmd.Room]
		if cmd.Room == "" || r == nil || r.IsSpace != space {
			return
		}
		switch cmd.Verb {
		case Inspect, CopyIdentifier, Report:
			allowed = true
		case Leave:
			allowed = !r.IsServerNotice
		case CopyAddress:
			allowed = r.CanonicalAlias != ""
		case SetFavorite, SetLowPriority, MarkUnread, ChooseNotifications:
			allowed = !space
		}
	})
	return allowed
}

// BeginMark freezes the menu's intended direction, not whatever a newer
// unread state would toggle to by the time the worker runs.
func (cmd Command) BeginMark(store *state.Store) *state.RoomMark {
	if cmd.Verb != MarkUnread {
		return nil
	}
	return store.PrepareRoomMark(cmd.Room, cmd.Enable)
}

type InvitationChoice uint8

const (
	ViewInvitation InvitationChoice = iota
	AcceptInvitation
	DeclineInvitation
	IgnoreInvitation
)

// Invitation rejects a replacement invite even when a stale action names the same room.
func Invitation(store *state.Store, room id.RoomID, inviter id.UserID, received time.Time, space bool, choice InvitationChoice) (state.Invite, bool) {
	var result state.Invite
	if room == "" || choice > IgnoreInvitation || choice == IgnoreInvitation && inviter == "" {
		return result, false
	}
	store.WithRLock(func(s *state.Store) {
		i, ok := s.Invites[room]
		if ok && i.RoomID == room && s.Rooms[room] == nil && i.IsSpace == space && i.Inviter == inviter && i.ReceivedAt.Equal(received) {
			result = i
		}
	})
	return result, result.RoomID != ""
}

// Summary returns a detached route from the exact parent that published this child.
func Summary(store *state.Store, parent, room id.RoomID, alias id.RoomAlias, space bool) (state.SpaceChildRoom, bool) {
	var result state.SpaceChildRoom
	store.WithRLock(func(s *state.Store) {
		p := s.Rooms[parent]
		if p == nil || !p.IsSpace || room == "" || room == parent || s.Rooms[room] != nil {
			return
		}
		if _, invited := s.Invites[room]; invited {
			return
		}
		if children, known := s.SpaceEdges[parent]; known && !slices.Contains(children, room) {
			return
		}
		for _, child := range s.SpaceHierarchy[parent] {
			if child.ID == room && child.IsSpace == space && child.CanonicalAlias == alias && len(child.Via) > 0 {
				result = child
				result.Via = slices.Clone(child.Via)
				break
			}
		}
	})
	return result, result.ID != ""
}
