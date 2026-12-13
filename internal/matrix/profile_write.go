// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

var (
	ErrProfileConflict     = errors.New("this profile field has changed since editing began")
	ErrProfileUnsupported  = errors.New("this homeserver does not allow changing this profile field")
	ErrInvalidProfileField = errors.New("invalid profile field value")
)

func profileWireValue(field ProfileField, p UserProfile) (any, error) {
	switch field {
	case ProfileStatus:
		if s := strings.TrimSpace(p.Status); s != "" {
			return s, nil
		}
	case ProfileBanner:
		if p.Banner != "" {
			u, err := p.Banner.Parse()
			if err != nil || !id.ValidateServerName(u.Homeserver) || !id.IsValidMediaID(u.FileID) {
				return nil, ErrInvalidProfileField
			}
			return string(p.Banner), nil
		}
	case ProfilePronouns:
		if len(p.Pronouns) > 0 {
			for _, set := range p.Pronouns {
				if strings.TrimSpace(set.Summary) == "" {
					return nil, ErrInvalidProfileField
				}
			}
			return slices.Clone(p.Pronouns), nil
		}
	case ProfileBio:
		if body := biographyBody(p.Bio); body != "" {
			return map[string]any{"m.text": []map[string]string{{"mimetype": "text/plain", "body": body}}}, nil
		}
	default:
		return nil, ErrInvalidProfileField
	}
	return nil, nil
}

// ownProfileSession pins outgoing requests to the client that owns the open form.
func (s *Service) ownProfileSession(owner id.UserID) (*mautrix.Client, uint64) {
	if s == nil || owner == "" || s.store == nil || s.selfUserID() != owner {
		return nil, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loggingOut.Load() || s.client == nil || s.client.Client == nil || s.client.Client.UserID != owner {
		return nil, 0
	}
	return s.client.Client, s.profileSessionID
}

func (s *Service) profileSessionActive(owner id.UserID, session uint64) bool {
	if s.selfUserID() != owner {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.loggingOut.Load() && session == s.profileSessionID
}

// SaveProfileEdit checks the selected field against its opening value before publishing a draft.
func (s *Service) SaveProfileEdit(ctx context.Context, owner id.UserID, field ProfileField, expected, draft UserProfile) (UserProfile, error) {
	cli, session := s.ownProfileSession(owner)
	if cli == nil {
		return UserProfile{}, ErrNotLoggedIn
	}
	current, err := s.RefreshUserProfile(ctx, owner)
	if err != nil {
		return UserProfile{}, err
	}
	if !s.profileSessionActive(owner, session) {
		return UserProfile{}, ErrNotLoggedIn
	}
	var equal bool
	switch field {
	case ProfileStatus:
		equal = current.Status == expected.Status
	case ProfileBio:
		equal = current.Bio == expected.Bio
	case ProfileBanner:
		equal = current.Banner == expected.Banner
	case ProfilePronouns:
		equal = slices.Equal(current.Pronouns, expected.Pronouns)
	default:
		return UserProfile{}, ErrInvalidProfileField
	}
	if !equal {
		return current, ErrProfileConflict
	}
	// Matrix profile writes do not support compare-and-swap; another client can still write after this read.
	return s.saveProfileField(ctx, owner, field, draft, cli, session)
}

// SaveOwnProfileField publishes only the selected global field for the account that opened the editor.
func (s *Service) SaveOwnProfileField(ctx context.Context, owner id.UserID, field ProfileField, draft UserProfile) (UserProfile, error) {
	cli, session := s.ownProfileSession(owner)
	if cli == nil {
		return UserProfile{}, ErrNotLoggedIn
	}
	return s.saveProfileField(ctx, owner, field, draft, cli, session)
}

func (s *Service) saveProfileField(ctx context.Context, owner id.UserID, field ProfileField, draft UserProfile, cli *mautrix.Client, session uint64) (UserProfile, error) {
	v, err := profileWireValue(field, draft)
	if err != nil {
		return UserProfile{}, err
	}
	if err = ctx.Err(); err != nil {
		return UserProfile{}, err
	}
	caps := s.ServerCapabilities()
	if !caps.CanSetProfileField(field) {
		return UserProfile{}, ErrProfileUnsupported
	}
	p, err := s.GetUserProfile(ctx, owner)
	if err != nil {
		return UserProfile{}, err
	}
	keys := []ProfileField{field}
	if field == ProfileBio && v == nil && len(p.bioKeys) > 0 {
		// Delete old formats before the preferred one so a partially completed clear cannot reveal an older biography.
		keys = slices.Clone(p.bioKeys)
		slices.Reverse(keys)
	}
	for _, key := range keys {
		if !caps.CanSetProfileField(key) {
			return UserProfile{}, ErrProfileUnsupported
		}
	}
	for _, key := range keys {
		if err = ctx.Err(); err != nil {
			return UserProfile{}, err
		}
		if !s.profileSessionActive(owner, session) {
			return UserProfile{}, ErrNotLoggedIn
		}
		private := profileWireLog.WithContext(ctx)
		if v == nil {
			err = cli.DeleteProfileField(private, string(key))
			if errors.Is(err, mautrix.MNotFound) {
				err = nil
			}
		} else {
			err = cli.SetProfileField(private, string(key), v)
		}
		if err != nil {
			if isEndpointUnsupported(err, http.StatusMethodNotAllowed) {
				err = ErrProfileUnsupported
			}
			return UserProfile{}, err
		}
	}
	if s.selfUserID() != owner {
		return UserProfile{}, ErrNotLoggedIn
	}
	s.mu.Lock()
	if s.loggingOut.Load() || session != s.profileSessionID {
		s.mu.Unlock()
		return UserProfile{}, ErrNotLoggedIn
	}
	delete(s.profileReads, owner)
	if current, ok := s.userProfiles.get(owner); ok {
		p = current
	}
	switch field {
	case ProfileBanner:
		p.Banner = draft.Banner
	case ProfileStatus:
		p.Status = strings.TrimSpace(draft.Status)
	case ProfilePronouns:
		p.Pronouns = slices.Clone(draft.Pronouns)
	case ProfileBio:
		p.Bio = biographyBody(draft.Bio)
		if v == nil {
			p.bioKeys = nil
		} else if !slices.Contains(p.bioKeys, ProfileBio) {
			p.bioKeys = append([]ProfileField{ProfileBio}, p.bioKeys...)
		}
	}
	s.userProfiles.put(owner, p, 0)
	s.mu.Unlock()
	s.notify()
	return p.clone(), nil
}
