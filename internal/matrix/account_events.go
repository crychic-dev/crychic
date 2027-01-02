// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"slices"

	"crychic/internal/backend"
)

type eventSubscription struct{ handle func(backend.Event) }

// Subscribe has handle receive the accounts' events until stop is called, on
// the goroutine where each happens. Subscribe before Start to miss none.
func (m *AccountManager) Subscribe(handle func(backend.Event)) (stop func()) {
	sub := &eventSubscription{handle}
	m.mu.Lock()
	// emit reads the slice without the lock, so it is replaced, not changed.
	m.subscribers = append(slices.Clip(m.subscribers), sub)
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.subscribers = slices.DeleteFunc(slices.Clone(m.subscribers), func(s *eventSubscription) bool { return s == sub })
	}
}

// emit delivers e. The caller must not hold mu, as subscribers read the
// accounts.
func (m *AccountManager) emit(e backend.Event) {
	m.mu.RLock()
	subscribers := m.subscribers
	m.mu.RUnlock()
	emitTo(subscribers, e)
}

func emitTo(subscribers []*eventSubscription, e backend.Event) {
	for _, s := range subscribers {
		s.handle(e)
	}
}
