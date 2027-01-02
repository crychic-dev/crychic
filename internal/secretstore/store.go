// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package secretstore

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/localsecurity"
)

// Store keeps small application secrets in the platform's protected store.
type Store interface {
	Get(account string) (string, bool, error)
	Set(account, value string) error
	Delete(account string) error
}

// Describer is optionally implemented by a Store to report backend metadata
// without prompting the user or reading secrets.
type Describer interface {
	DescribeBackend() localsecurity.BackendInfo
}

// Describe returns backend metadata for store. It returns a zero BackendInfo
// when store is nil or does not expose backend details.
func Describe(store Store) localsecurity.BackendInfo {
	if store == nil {
		return localsecurity.BackendInfo{}
	}
	if d, ok := store.(Describer); ok {
		return d.DescribeBackend()
	}
	switch s := store.(type) {
	case core.Secrets:
		return fromCoreSecrets(s)
	case *core.Secrets:
		if s == nil {
			return localsecurity.BackendInfo{}
		}
		return fromCoreSecrets(*s)
	default:
		return localsecurity.BackendInfo{}
	}
}

func fromCoreSecrets(s core.Secrets) localsecurity.BackendInfo {
	b := s.Backend()
	return localsecurity.BackendInfo{
		Kind:      string(b.Kind),
		Name:      b.Name,
		Detail:    b.Detail,
		Service:   s.Service,
		Available: b.Available,
	}
}
