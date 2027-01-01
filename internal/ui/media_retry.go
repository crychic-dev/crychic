// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/ui/kit"
)

// retryFailedResource keeps one timer per mounted, failed request. The
// backend owns the backoff; a recovery can wake only an unblocked request.
// The returned function starts a fresh budget for an explicit retry.
func retryFailedResource[K comparable, V any](cx *core.Scope, res *core.Resource[V], key func() (K, bool), generation *core.Signal[uint64], limit int, retryAfter func(K) (time.Duration, bool)) func() {
	var last K
	var lastGen uint64
	var timer *kit.ScopeTimer
	attempts := 0
	reset := func() {
		if timer != nil {
			timer.Cancel()
		}
		attempts = 0
		res.Refetch()
	}
	cx.Effect(func() {
		k, ok := key()
		if timer != nil {
			timer.Cancel()
		}
		if k != last || !ok {
			last = k
			attempts = 0
			if generation != nil {
				lastGen = generation.GetUntracked()
			}
		}
		if !ok || res.Loading() {
			return
		}
		if res.Err() == nil {
			attempts = 0
			return
		}
		delay, retryable := retryAfter(k)
		if generation != nil {
			if gen := generation.Get(); gen != lastGen {
				lastGen = gen
				if delay == 0 {
					reset()
					return
				}
			}
		}
		if !retryable || attempts >= limit {
			return
		}
		if timer == nil {
			timer = kit.NewScopeTimer(cx)
		}
		timer.After(max(delay, 250*time.Millisecond), func() {
			if current, valid := key(); valid && current == k && res.Err() != nil && !res.Loading() {
				attempts++
				res.Refetch()
			}
		})
	})
	return reset
}
