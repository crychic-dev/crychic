// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"testing"

	"pingwink/internal/application/account"
	"pingwink/internal/application/composer"
	"pingwink/internal/state"
)

func TestSignInLifetimes(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := New(ctx, "@alice:test")
	t.Cleanup(s.Close)
	target := state.TimelineTarget{Room: "!garden:test"}
	drafts := s.Drafts()
	drafts.EditDraft(target, composer.Draft{Text: "first"})
	pending, _ := drafts.BeginSend(target)
	form := s.OpenProfile(account.ProfileValues{Name: "Alice"})
	s.CloseProfile()
	if form.Context().Err() == nil || s.Context().Err() != nil || s.Drafts() != drafts || drafts.Draft(target).Text != "first" {
		t.Fatal("closing settings must end only the form")
	}
	next := s.OpenProfile(account.ProfileValues{Name: "Alice"})
	write := next.Status.BeginWrite()
	cancel()
	drafts.EditDraft(target, composer.Draft{Text: "late"})
	if pending.Finish(nil) || write.Finish(nil) || next.Context().Err() == nil || drafts.Draft(target).Text != "" {
		t.Fatal("a canceled sign-in retained a live task")
	}
	s.Close()
	s.Close()

	other := New(t.Context(), s.Account())
	defer other.Close()
	other.Drafts().EditDraft(target, composer.Draft{Text: "new"})
	if other.Drafts() == drafts || drafts.Draft(target).Text != "" || other.Drafts().Draft(target).Text != "new" {
		t.Fatal("same account, different sign-ins shared drafts")
	}
}
