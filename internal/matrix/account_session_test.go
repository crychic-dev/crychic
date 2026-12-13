// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"maunium.net/go/mautrix"

	"pingwink/internal/application/account"
	"pingwink/internal/application/session"
	"pingwink/internal/state"
)

func holdAccountRequest(t *testing.T) (*Service, *state.Store, func(), func()) {
	t.Helper()
	started, release := make(chan struct{}), make(chan struct{})
	versions := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	svc, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
			io.WriteString(w, "{}")
		case <-r.Context().Done():
		}
	}, versions)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	return svc, st, func() {
		t.Helper()
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("account operation not dispatched")
		}
	}, func() { close(release) }
}

func TestAccountWritesCannotCrossSignIn(t *testing.T) {
	for _, op := range []struct {
		name  string
		write func(context.Context, *Service) error
	}{
		{"name", func(ctx context.Context, s *Service) error { return s.SetOwnDisplayName(ctx, "Old name") }},
		{"avatar", func(ctx context.Context, s *Service) error { return s.ClearOwnAvatar(ctx) }},
		{"status", func(ctx context.Context, s *Service) error { return s.SetOwnStatusMessage(ctx, "Old status") }},
		{"timezone", func(ctx context.Context, s *Service) error { return s.SetOwnTimeZone(ctx, "Europe/Paris") }},
	} {
		t.Run(op.name, func(t *testing.T) {
			svc, st, wait, release := holdAccountRequest(t)
			result := make(chan error, 1)
			go func() { result <- op.write(t.Context(), svc) }()
			wait()
			// The next sign-in uses the same Matrix ID and device.
			svc.mu.Lock()
			svc.profileSessionID++
			svc.mu.Unlock()
			st.WithLock(func(s *state.Store) {
				s.Account.DisplayName = "New name"
				s.Account.AvatarMXC = "mxc://example.org/new"
				s.Account.TimeZone = "UTC"
				s.StatusMessages[s.Account.UserID] = "New status"
			})
			release()
			if err := <-result; !errors.Is(err, ErrNotLoggedIn) {
				t.Fatalf("old result: %v", err)
			}
			if st.Account.DisplayName != "New name" || st.Account.AvatarMXC != "mxc://example.org/new" || st.Account.TimeZone != "UTC" || st.StatusMessages[st.Account.UserID] != "New status" {
				t.Fatal("expired operation changed the current account")
			}
			if _, ok := svc.cachedUserProfile(st.Account.UserID); ok {
				t.Fatal("old operation repopulated the public profile cache")
			}
		})
	}
}

func TestPresenceChangeBetweenReadAndWrite(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var writes atomic.Int32
	svc, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			close(started)
			<-release
			io.WriteString(w, `{"presence":"online","status_msg":"before"}`)
			return
		}
		writes.Add(1)
		io.WriteString(w, "{}")
	}, nil)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	result := make(chan error, 1)
	go func() { result <- svc.publishPresence(t.Context(), nil) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("missing presence read")
	}
	st.WithLock(func(s *state.Store) { s.Account.DeviceID = "replacement" })
	close(release)
	if err := <-result; !errors.Is(err, ErrNotLoggedIn) || writes.Load() != 0 {
		t.Fatalf("stale follow-up err=%v writes=%d", err, writes.Load())
	}
}

func TestDelayedPresenceWritePreservesNewDraft(t *testing.T) {
	svc, st, wait, release := holdAccountRequest(t)
	s := session.New(t.Context(), st.Account.UserID)
	p := s.OpenProfile(account.ProfileValues{})
	p.Status.Edit("  first  ")
	write := p.Status.BeginWrite()
	args, ctx := write.Value(), p.Context()
	result := make(chan error, 1)
	go func() { result <- svc.SetOwnStatusMessage(ctx, args) }()
	wait()
	p.Status.Edit("second")
	p.TimeZone.Edit("Asia/Taipei")
	p.EditName()
	p.CancelName()
	release()
	err := <-result
	if err != nil {
		t.Fatal(err)
	}
	if write.Finish(err) || p.Status.Saving() || !p.Status.Dirty() || p.Status.Text() != "second" || p.TimeZone.Text() != "Asia/Taipei" || !p.TimeZone.Dirty() {
		t.Fatal("name edit or old response changed unrelated or newer edits")
	}
	if st.StatusMessages[s.Account()] != "first" || p.Status.Saved() != "first" {
		t.Fatal("saved value must still reflect completed command")
	}
}

func TestEarlierReadCannotUndoTimeZoneRemoval(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	svc, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			close(started)
			<-release
			io.WriteString(w, `{"m.tz":"Europe/London"}`)
		case http.MethodDelete:
			io.WriteString(w, "{}")
		default:
			t.Error("unexpected request")
		}
	}, v)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	st.Account.TimeZone = "Europe/London"
	result := make(chan error, 1)
	go func() { _, err := svc.GetOwnTimeZone(t.Context()); result <- err }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("refresh not dispatched")
	}
	if err := svc.SetOwnTimeZone(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("superseded read: %v", err)
	}
	cached, ok := svc.cachedUserProfile(st.Account.UserID)
	if !ok || cached.TimeZone != "" || st.Account.TimeZone != "" {
		t.Fatal("superseded read restored a removed value")
	}
}

func TestAvatarDoesNotPublishAfterAccountSwitch(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var updates atomic.Int32
	svc, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			updates.Add(1)
			io.WriteString(w, "{}")
			return
		}
		close(started)
		<-release
		io.WriteString(w, `{"content_uri":"mxc://example.org/example"}`)
	}, &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	svc.client.Account = &database.Account{UserID: st.Account.UserID}
	svc.media = NewMediaManager(&hicliSession{client: svc.client}, nil)
	file := filepath.Join(t.TempDir(), "avatar.png")
	if err := os.WriteFile(file, []byte("synthetic media"), 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- svc.SetOwnAvatar(t.Context(), file, "avatar.png", "image/png") }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("upload not dispatched")
	}
	st.WithLock(func(s *state.Store) { s.Account.UserID = "@other:e" })
	close(release)
	if err := <-done; !errors.Is(err, ErrNotLoggedIn) || updates.Load() != 0 || st.Account.AvatarMXC != "" {
		t.Fatalf("avatar crossed sign-in: err=%v, profile updates=%d", err, updates.Load())
	}
}
