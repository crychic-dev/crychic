// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"errors"
	"testing"
)

func TestBackgroundTickets(t *testing.T) {
	var b Background
	calls := 0
	failed := errors.New("rename failed")
	commit := func() error { calls++; return failed }
	a := b.Begin(t.Context())
	second := b.Begin(t.Context())
	if a.Context.Err() == nil || b.Current(a) {
		t.Fatal("superseded import still live")
	}
	if ok, _ := b.Finish(a, commit); ok || !b.Current(second) {
		t.Fatal("late result superseded new request")
	}
	if ok, err := b.Finish(second, commit); !ok || err != failed || second.Context.Err() == nil {
		t.Fatal("failure lost")
	}
	if ok, _ := b.Finish(second, commit); ok {
		t.Fatal("duplicate accepted")
	}
	parent, cancel := context.WithCancel(t.Context())
	third := b.Begin(parent)
	cancel()
	if ok, _ := b.Finish(third, commit); ok || calls != 1 {
		t.Fatal("published after shutdown")
	}
	b.Cancel()
}
