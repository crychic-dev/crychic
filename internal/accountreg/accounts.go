// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package accountreg

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
)

const (
	Version = 1
)

type Entry struct {
	IsGuest       bool   `json:"is_guest,omitempty"`
	ID            string `json:"id"`
	UserID        string `json:"user_id,omitempty"`
	HomeserverURL string `json:"homeserver_url,omitempty"`
	DisplayName   string `json:"display_name,omitempty"`
	AvatarMXC     string `json:"avatar_mxc,omitempty"`
	// MigratePrefs marks an account moved from a single-account install whose
	// preferences still need importing from the legacy device file.
	MigratePrefs bool `json:"migrate_prefs,omitempty"`
}

type Registry struct {
	Version         int     `json:"version"`
	ActiveAccountID string  `json:"active_account_id,omitempty"`
	Accounts        []Entry `json:"accounts,omitempty"`
}

func NewID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

func ValidID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func (r Registry) Clone() Registry {
	r.Accounts = slices.Clone(r.Accounts)
	return r
}

func (r Registry) Find(id string) (Entry, bool) {
	for _, e := range r.Accounts {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

func (r Registry) FindByUserID(userID string) (Entry, bool) {
	for _, e := range r.Accounts {
		if userID != "" && e.UserID == userID {
			return e, true
		}
	}
	return Entry{}, false
}

func (r *Registry) Normalize() {
	r.Version = Version
	seen := make(map[string]bool)
	var accounts []Entry
	for _, e := range r.Accounts {
		if ValidID(e.ID) && !seen[e.ID] {
			accounts = append(accounts, e)
			seen[e.ID] = true
		}
	}
	r.Accounts = accounts
	if !seen[r.ActiveAccountID] {
		r.ActiveAccountID = ""
		if len(accounts) > 0 {
			r.ActiveAccountID = accounts[0].ID
		}
	}
}
