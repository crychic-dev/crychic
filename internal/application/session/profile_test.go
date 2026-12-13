// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"testing"

	"pingwink/internal/application/account"
)

func TestNameEditIsFieldLocal(t *testing.T) {
	s := New(t.Context(), "@alice:example.org")
	p := s.OpenProfile(account.ProfileValues{Name: "Alice", Status: "old", TimeZone: "UTC"})
	p.Status.Edit("  unsaved  ")
	p.TimeZone.Edit("America/Toronto")
	check := func() {
		t.Helper()
		if p.Status.Text() != "  unsaved  " || !p.Status.Dirty() || p.TimeZone.Text() != "America/Toronto" || !p.TimeZone.Dirty() {
			t.Fatal("unrelated edits lost")
		}
	}
	p.EditName()
	check()
	p.Name.Edit("New")
	p.CancelName()
	check()
	if p.Name.Text() != "Alice" || p.EditingName() || p.Name.Dirty() {
		t.Fatal("cancel did not reset just the display name")
	}
	if s.OpenProfile(account.ProfileValues{Name: "replacement"}) != p {
		t.Fatal("re-entering a live page created a new form")
	}
	check()

	p.EditName()
	p.Name.Edit("First")
	write := p.Name.BeginWrite()
	p.CancelName()
	p.EditName()
	p.Name.Edit("Second")
	if p.FinishName(write, nil) || !p.EditingName() || p.Name.Text() != "Second" || p.Name.Saving() {
		t.Fatal("save after cancel closed or replaced the new edit")
	}
	if !p.FinishName(p.Name.BeginWrite(), nil) || p.EditingName() || p.Name.Saved() != "Second" {
		t.Fatal("active save failed")
	}
	check()
}

func TestStatusWriteCannotConsumeNewerInput(t *testing.T) {
	for _, tc := range []struct {
		name, submitted, typed string
		fail                   bool
	}{
		{"success", "A", "B", false},
		{"failure", "A", "B", true},
		{"clear", "  ", "B", false},
		{"type then clear", "A", "", false},
		{"same text again", "A", "A", false},
		{"same text after failure", "A", "A", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(t.Context(), "@alice:example.org")
			p := s.OpenProfile(account.ProfileValues{Status: "old"})
			f := p.Status
			f.Edit(tc.submitted)
			write := f.BeginWrite()
			if write == nil || f.BeginWrite() != nil || !f.Saving() {
				t.Fatal("write reservation not exclusive")
			}
			f.Edit("B")
			f.Edit(tc.typed)
			var err error
			if tc.fail {
				err = errors.New("offline")
			}
			if write.Finish(err) || f.Text() != tc.typed || !f.Dirty() || f.Err() != nil || f.Saving() {
				t.Fatal("stale write altered a newer draft")
			}
			wantSaved := "A"
			if tc.submitted == "  " {
				wantSaved = ""
			}
			if tc.fail {
				wantSaved = "old"
			}
			if f.Saved() != wantSaved {
				t.Fatalf("saved = %q, want %q", f.Saved(), wantSaved)
			}
			current := f.BeginWrite()
			if write.Finish(nil) || !f.Saving() || current.Value() != tc.typed {
				t.Fatal("earlier completion released the wrong pending write")
			}
			if !current.Finish(nil) || f.Dirty() || f.Saved() != tc.typed {
				t.Fatal("latest text not saved")
			}
		})
	}
}

func TestFieldRequestLifetime(t *testing.T) {
	s := New(t.Context(), "@alice:example.org")
	p := s.OpenProfile(account.ProfileValues{TimeZone: "UTC"})
	f := p.TimeZone
	older, newer := f.BeginRead(), f.BeginRead()
	if older.Finish("Asia/Tokyo", nil) || !newer.Finish("Europe/London", nil) || f.Text() != "Europe/London" {
		t.Fatal("a stale zone read won")
	}
	delayed := f.BeginRead()
	f.Edit("")
	if f.BeginRead() != nil {
		t.Fatal("started a read over a dirty field")
	}
	clear := f.BeginWrite()
	if clear.Value() != "" || !clear.Finish(nil) || delayed.Finish("UTC", nil) || f.Text() != "" {
		t.Fatal("read restored a cleared time zone")
	}
	f.Edit("  Asia/Tokyo  ")
	failed := f.BeginWrite()
	err := errors.New("offline")
	if failed.Value() != "Asia/Tokyo" || !failed.Finish(err) || f.Err() != err || f.Text() != "  Asia/Tokyo  " || !f.Dirty() {
		t.Fatal("failed save lost the draft")
	}
	retry := f.BeginWrite()
	if !retry.Finish(nil) || f.Err() != nil || f.Text() != "Asia/Tokyo" || f.Dirty() {
		t.Fatal("retry failed to normalize the accepted value")
	}

	f.Edit("UTC")
	old := f.BeginWrite()
	s.CloseProfile()
	next := s.OpenProfile(account.ProfileValues{})
	next.TimeZone.Edit("UTC")
	fresh := next.TimeZone.BeginWrite()
	if p.Context().Err() != context.Canceled || old.Finish(nil) || !next.TimeZone.Saving() || next.TimeZone.Saved() != "" {
		t.Fatal("closed editor affected another form")
	}
	s.Close()
	if fresh.Finish(nil) || s.OpenProfile(account.ProfileValues{}) != nil || next.Context().Err() != context.Canceled {
		t.Fatal("an expired sign-in still accepts account writes")
	}
}
