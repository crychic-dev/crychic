// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package appearance reads desktop appearance preferences without changing them.
package appearance

import (
	"context"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// Preference distinguishes an explicit off from a signal the platform does not supply.
type Preference uint8

const (
	Unknown Preference = iota
	Off
	On
	NoPreference
)

// Snapshot contains native values only; a zero color means unavailable, not opaque black.
type Snapshot struct {
	Dark, HighContrast, ReduceTransparency, ReduceMotion Preference
	Accent, Background, Foreground                       core.Color
}

// Source publishes complete snapshots until cancellation, including an empty snapshot on service loss.
type Source func(context.Context, func(Snapshot))

// Subscribe delivers at most one pending update to the UI queue and invalidates it on unsubscribe.
func Subscribe(source Source, post func(func()), apply func(Snapshot)) func() {
	if source == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var latest, delivered Snapshot
	var pending, initialized bool
	go source(ctx, func(s Snapshot) {
		mu.Lock()
		latest = s
		if ctx.Err() != nil || pending || initialized && latest == delivered {
			mu.Unlock()
			return
		}
		pending = true
		mu.Unlock()
		post(func() {
			mu.Lock()
			pending = false
			s := latest
			if ctx.Err() != nil || initialized && s == delivered {
				mu.Unlock()
				return
			}
			delivered, initialized = s, true
			mu.Unlock()
			apply(s)
		})
	})
	return cancel
}
