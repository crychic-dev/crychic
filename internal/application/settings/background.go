// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package settings owns decisions that outlive individual settings controls.
package settings

import "context"

// Background serializes picker results and prepared stills in one visit.
// The owner dispatches and accepts on its queue; workers see only Context.
type Background struct {
	current *Import
}

type Import struct {
	Context context.Context
	cancel  context.CancelFunc
}

func (b *Background) Begin(parent context.Context) *Import {
	b.Cancel()
	ctx, cancel := context.WithCancel(parent)
	b.current = &Import{ctx, cancel}
	return b.current
}

func (b *Background) Cancel() {
	if b.current != nil {
		b.current.cancel()
		b.current = nil
	}
}

func (b *Background) Current(r *Import) bool {
	return r != nil && b.current == r && r.Context.Err() == nil
}

// Finish consumes the ticket even on failure. A missing commit represents
// a cancelled picker or a failure before a file was staged.
func (b *Background) Finish(r *Import, commit func() error) (bool, error) {
	if !b.Current(r) {
		return false, nil
	}
	b.current = nil
	defer r.cancel()
	if commit == nil {
		return true, nil
	}
	return true, commit()
}
