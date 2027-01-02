// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"slices"
	"strings"

	"crychic/internal/hicli/database"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// GetRoomSource reads the room's current state and sticky events. It loads
// the full member list first when this device has not, so no server is left
// out.
func (s *Service) GetRoomSource(ctx context.Context, roomID id.RoomID) (*mxmodel.RoomSource, error) {
	if s.client == nil || s.client.DB == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	fetchMembers := true
	if dbRoom, err := s.client.DB.Room.Get(ctx, roomID); err == nil && dbRoom != nil && dbRoom.HasMemberList {
		fetchMembers = false
	}
	evts, err := s.client.GetRoomState(ctx, roomID, true, fetchMembers, false)
	if err != nil {
		return nil, err
	}
	src := roomSourceFrom(evts)
	if src.Sticky, err = s.sticky.Events(ctx, roomID); err != nil {
		return nil, err
	}
	return src, nil
}

func roomSourceFrom(evts []*database.Event) *mxmodel.RoomSource {
	src := &mxmodel.RoomSource{}
	servers := make(map[string]*mxmodel.RoomServer)
	server := func(name string) *mxmodel.RoomServer {
		srv, ok := servers[name]
		if !ok {
			srv = &mxmodel.RoomServer{Name: name}
			servers[name] = srv
		}
		return srv
	}
	for _, evt := range evts {
		if evt == nil || evt.StateKey == nil {
			continue
		}
		switch evt.Type {
		case event.StateMember.Type:
			src.Members++
			var c struct {
				Membership event.Membership `json:"membership"`
			}
			if json.Unmarshal(evt.Content, &c) == nil && c.Membership == event.MembershipJoin {
				if name := id.UserID(*evt.StateKey).Homeserver(); name != "" {
					server(name).Joined++
				}
			}
			continue
		case event.StateCanonicalAlias.Type:
			var c event.CanonicalAliasEventContent
			if json.Unmarshal(evt.Content, &c) == nil {
				for _, alias := range append([]id.RoomAlias{c.Alias}, c.AltAliases...) {
					if _, name, ok := strings.Cut(string(alias), ":"); ok && name != "" {
						server(name).Alias = true
					}
				}
			}
		}
		src.State = append(src.State, mxmodel.RoomStateEntry{Type: evt.Type, StateKey: *evt.StateKey, EventID: evt.ID})
	}
	for _, srv := range servers {
		src.Servers = append(src.Servers, *srv)
	}
	slices.SortFunc(src.Servers, func(a, b mxmodel.RoomServer) int {
		return cmp.Or(cmp.Compare(b.Joined, a.Joined), strings.Compare(a.Name, b.Name))
	})
	slices.SortFunc(src.State, func(a, b mxmodel.RoomStateEntry) int {
		return cmp.Or(strings.Compare(a.Type, b.Type), strings.Compare(a.StateKey, b.StateKey))
	})
	return src
}
