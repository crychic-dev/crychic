// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// ScopeTimer owns one replaceable timer on the UI goroutine. Both cleanup
// and scheduling belong to cx, even inside a transient effect or handler.
type ScopeTimer struct {
	cx   *core.Scope
	stop func() bool
	gen  uint64
}

func NewScopeTimer(cx *core.Scope) *ScopeTimer {
	t := &ScopeTimer{cx: cx}
	cx.Run(func() { cx.Cleanup(t.Cancel) })
	return t
}

func (t *ScopeTimer) After(d time.Duration, fn func()) {
	t.Cancel()
	if t.cx.Disposed() {
		return
	}
	gen := t.gen
	t.cx.Run(func() {
		t.stop = t.cx.AfterFunc(d, func() {
			if gen != t.gen || t.cx.Disposed() {
				return
			}
			t.stop = nil
			fn()
		})
	})
}

func (t *ScopeTimer) Cancel() {
	if t.stop != nil {
		t.gen++
		t.stop()
		t.stop = nil
	}
}

func (t *ScopeTimer) Active() bool { return t.stop != nil }

func (t *ScopeTimer) OwnedBy(cx *core.Scope) bool { return t.cx == cx }

// NewDelayedFlag follows active, delaying only the change to true.
func NewDelayedFlag(cx *core.Scope, delay time.Duration, active func() bool) *core.Signal[bool] {
	visible := core.NewSignal(cx, false)
	timer := NewScopeTimer(cx)
	core.Watch(cx, active, func(on bool) {
		if !on || delay <= 0 {
			timer.Cancel()
			visible.Set(on)
			return
		}
		timer.After(delay, func() { visible.Set(true) })
	})
	return visible
}

const IndicatorDelay = 150 * time.Millisecond

func DelayedIndicator(cx *core.Scope, pending func() bool) func() bool {
	visible := core.NewSignal(cx, false)
	timer := NewScopeTimer(cx)
	cx.Effect(func() {
		timer.Cancel()
		visible.Set(false)
		if pending() {
			timer.After(IndicatorDelay, func() { visible.Set(true) })
		}
	})
	return visible.Get
}
