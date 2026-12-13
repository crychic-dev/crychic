// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"io"

	"github.com/rs/zerolog"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// Mautrix's debug request logger includes JSON bodies. Keep profile traffic out of exported logs.
var profileWireLog = zerolog.New(io.Discard).Level(zerolog.ErrorLevel)

// GetUserProfile returns global fields from the shared profile cache or the homeserver.
func (s *Service) GetUserProfile(ctx context.Context, userID id.UserID) (UserProfile, error) {
	if err := ctx.Err(); err != nil {
		return UserProfile{}, err
	}
	if p, ok := s.cachedUserProfile(userID); ok && p.Loaded {
		return p, nil
	}
	return s.RefreshUserProfile(ctx, userID)
}

// RefreshUserProfile bypasses the cache without replacing a good snapshot on failure.
func (s *Service) RefreshUserProfile(ctx context.Context, userID id.UserID) (UserProfile, error) {
	if s == nil || userID == "" {
		return UserProfile{}, ErrClientUnavailable
	}
	s.mu.Lock()
	if s.loggingOut.Load() || s.client == nil || s.client.Client == nil {
		s.mu.Unlock()
		return UserProfile{}, ErrClientUnavailable
	}
	cli := s.client.Client
	if s.profileReads == nil {
		s.profileReads = make(map[id.UserID]uint64)
	}
	s.profileReadSeq++
	seq := s.profileReadSeq
	s.profileReads[userID] = seq
	s.mu.Unlock()

	resp, err := cli.GetProfile(profileWireLog.WithContext(ctx), userID)
	p := parseUserProfile(resp)
	changed := false
	finish := func(st *state.Store) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.profileReads[userID] != seq {
			err = context.Canceled
			return
		}
		delete(s.profileReads, userID)
		if err != nil {
			return
		}
		if ctx.Err() != nil || s.loggingOut.Load() || s.client == nil || s.client.Client != cli {
			err = context.Canceled
			return
		}
		if !p.Loaded {
			err = errors.New("empty Matrix profile response")
			return
		}
		if st != nil && userID == cli.UserID {
			if st.Account.UserID != userID {
				err = context.Canceled
				return
			}
			if st.Account.TimeZone != p.TimeZone {
				st.Account.TimeZone = p.TimeZone
				changed = true
			}
		}
		if s.userProfiles == nil {
			s.userProfiles = newTTLCache[id.UserID, UserProfile](userProfileCacheMax, userProfileCacheTTL)
		}
		s.userProfiles.put(userID, p, 0)
	}
	if s.store != nil {
		s.store.WithLock(finish)
	} else {
		finish(nil)
	}
	if err != nil {
		return UserProfile{}, err
	}
	if changed {
		s.notify()
	}
	return p.clone(), nil
}
