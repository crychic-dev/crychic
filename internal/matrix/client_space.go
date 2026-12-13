// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"strings"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// EnsureSpaceHierarchy starts discovery on first use or when the previous success expires.
func (s *Service) EnsureSpaceHierarchy(spaceID id.RoomID) {
	s.startHierarchy(spaceID, false, nil)
}

// RetrySpaceHierarchy retries a failed request at the user's direction.
func (s *Service) RetrySpaceHierarchy(spaceID id.RoomID) {
	s.startHierarchy(spaceID, true, nil)
}

func (s *Service) clearDiscovery() {
	if s.store != nil {
		s.store.WithLock(func(st *state.Store) { st.ClearDiscoveryLocked() })
	}
}

// Discover starts or explicitly retries a direct-child query for this sign-in.
func (a *SignIn) Discover(parent id.RoomID, retry bool) {
	a.service.startHierarchy(parent, retry, a)
}

func (s *Service) startHierarchy(parent id.RoomID, retry bool, owner *SignIn) {
	if s == nil || s.store == nil || !roomIDValid(parent) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	var cli *mautrix.Client
	var load *state.Discovery
	s.store.WithLock(func(st *state.Store) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stopped || s.loggingOut.Load() || s.client == nil || s.client.Client == nil || owner != nil && s.signIn != owner {
			return
		}
		cli = s.client.Client
		if cli.HomeserverURL != nil && cli.UserID == st.Account.UserID {
			load = st.StartDiscoveryLocked(parent, retry, time.Now(), cancel)
		}
	})
	if load == nil {
		cancel()
		return
	}
	s.notify()
	go func() {
		defer cancel()
		rooms, err := readHierarchy(ctx, cli, parent)
		phase := state.DiscoveryLoaded
		switch {
		case errors.Is(err, mautrix.MForbidden):
			phase = state.DiscoveryDenied
		case err != nil || ctx.Err() != nil:
			phase = state.DiscoveryFailed
		}
		published := false
		s.store.WithLock(func(st *state.Store) {
			if owner == nil || owner.Current() {
				published = st.FinishDiscoveryLocked(load, phase, rooms, time.Now())
			}
		})
		if published {
			s.notify()
		}
	}()
}

func readHierarchy(ctx context.Context, cli *mautrix.Client, parent id.RoomID) ([]state.SpaceChildRoom, error) {
	depth := 1
	req := mautrix.ReqHierarchy{Limit: 100, MaxDepth: &depth}
	tokens := make(map[string]bool)
	via := make(map[id.RoomID][]string)
	seen := make(map[id.RoomID]bool)
	var children []state.SpaceChildRoom
	var foundRoot bool
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, err := cli.Hierarchy(ctx, parent, &req)
		if err != nil {
			return nil, err
		}
		if page == nil || tokens[page.NextBatch] {
			return nil, errors.New("invalid space hierarchy page")
		}
		for _, chunk := range page.Rooms {
			if chunk == nil || !roomIDValid(chunk.RoomID) {
				continue
			}
			rid := chunk.RoomID
			if rid == parent {
				foundRoot = true
				for _, edge := range chunk.ChildrenState {
					if edge == nil || edge.Type.Type != event.StateSpaceChild.Type || edge.StateKey == nil {
						continue
					}
					child := id.RoomID(*edge.StateKey)
					if child != parent && roomIDValid(child) {
						via[child] = linkServers(edge.Content.VeryRaw)
					}
				}
				continue
			}
			if seen[rid] {
				continue
			}
			seen[rid] = true
			name := strings.TrimSpace(chunk.Name)
			if name == "" {
				name = string(chunk.CanonicalAlias)
			}
			if name == "" {
				name = string(rid)
			}
			children = append(children, state.SpaceChildRoom{
				ID: rid, CanonicalAlias: chunk.CanonicalAlias, Name: name,
				Abbr: state.AbbrFor(name), Topic: strings.TrimSpace(chunk.Topic),
				AvatarMXC: chunk.AvatarURL, NumJoinedMembers: chunk.NumJoinedMembers,
				IsSpace: chunk.RoomType == event.RoomTypeSpace, JoinRule: chunk.JoinRule,
				Encryption: chunk.Encryption, RoomVersion: string(chunk.RoomVersion),
				ColorIndex: state.ColorIndexFor(string(rid)),
			})
		}
		if page.NextBatch == "" {
			break
		}
		req.From = page.NextBatch
		tokens[req.From] = true
	}
	if !foundRoot {
		return nil, errors.New("space hierarchy missing requested root")
	}
	// Pages are a walk, not edges. Only the requested space's state grants a path.
	out := children[:0]
	for _, child := range children {
		if child.Via = via[child.ID]; len(child.Via) > 0 {
			out = append(out, child)
		}
	}
	clear(children[len(out):])
	return out, nil
}

// GetRoomSummary fetches public metadata for an unjoined room or space
// (name, topic, avatar, canonical alias, member count) via MSC3266 / Matrix
// room summary.
func (s *Service) GetRoomSummary(ctx context.Context, roomIDOrAlias string, via []string) (*state.SpaceChildRoom, error) {
	if s == nil || s.client == nil || !s.client.IsLoggedIn() || s.client.Client == nil || s.client.Client.HomeserverURL == nil {
		return nil, ErrNotLoggedIn
	}
	target := strings.TrimSpace(roomIDOrAlias)
	if target == "" {
		return nil, errors.New("empty room target")
	}
	resp, err := s.client.Client.GetRoomSummary(ctx, target, via...)
	if err != nil || resp == nil {
		return nil, err
	}
	name := strings.TrimSpace(resp.Name)
	if name == "" {
		if resp.CanonicalAlias != "" {
			name = string(resp.CanonicalAlias)
		} else if resp.RoomID != "" {
			name = string(resp.RoomID)
		} else {
			name = target
		}
	}
	colorKey := string(resp.RoomID)
	if colorKey == "" {
		colorKey = target
	}
	enc := resp.Encryption
	if enc == "" {
		enc = resp.UnstableEncryption
	}
	ver := resp.RoomVersion
	if ver == "" {
		ver = resp.UnstableRoomVersion
	}
	if ver == "" {
		ver = resp.UnstableRoomVersionOld
	}
	return &state.SpaceChildRoom{
		ID:               resp.RoomID,
		CanonicalAlias:   resp.CanonicalAlias,
		Name:             name,
		Abbr:             state.AbbrFor(name),
		Topic:            strings.TrimSpace(resp.Topic),
		AvatarMXC:        resp.AvatarURL,
		NumJoinedMembers: resp.NumJoinedMembers,
		IsSpace:          resp.RoomType == event.RoomTypeSpace,
		JoinRule:         resp.JoinRule,
		Encryption:       enc,
		RoomVersion:      string(ver),
		ColorIndex:       state.ColorIndexFor(colorKey),
		Via:              via,
	}, nil
}
