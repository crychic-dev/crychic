// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"go.mau.fi/gomuks/pkg/hicli"
	"go.mau.fi/gomuks/pkg/hicli/database"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/cache"
	"pingwink/internal/config"
	"pingwink/internal/state"
)

func TestAuthenticatedGeneration(t *testing.T) {
	s := newHicliTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{}"))
	}))
	acc := &database.Account{UserID: inviteSelf, DeviceID: "DEVICE"}
	s.storeLocalAccount(acc)
	first := s.CurrentSignIn()
	if !first.Current() || first.UserID() != inviteSelf {
		t.Fatal("restored account has no generation")
	}
	s.clearMemoryCaches()
	s.storeLocalAccount(acc)
	if s.CurrentSignIn() != first || first.Context().Err() != nil {
		t.Fatal("sync reset or repeated account replaced the sign-in")
	}
	old, err := s.accountForWrite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.publishAccount(func(st *state.Store) { st.Account.LoggedIn = false })
	s.storeLocalAccount(acc)
	second := s.CurrentSignIn()
	if !second.Current() || first.Current() || first.Context().Err() == nil {
		t.Fatal("missed same-client sign-out between observations")
	}
	if err := old.commit(t.Context(), func(*state.Store) { t.Fatal("stale commit") }); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("old account commit: %v", err)
	}
	if err := s.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.CurrentSignIn() != nil || second.Context().Err() == nil {
		t.Fatal("logout did not revoke the second lifetime")
	}
	s.client.Client.UserID = inviteSelf
	s.storeLocalAccount(acc)
	third := s.CurrentSignIn()
	if !third.Current() || third.media == second.media || third.client == second.client {
		t.Fatal("new login reused an old handle")
	}
	s.endSignIn(true)
	s.endSignIn(true)
	s.storeLocalAccount(acc)
	if third.Current() || s.CurrentSignIn() != nil || third.Context().Err() == nil {
		t.Fatal("stop admitted late account information")
	}
}

func TestRestoreDoesNotPrewarmUnmeasuredPortraits(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !(r.URL.Path == "/_matrix/client/v3/presence/"+inviteSelf.String()+"/status" || r.URL.Path == "/_matrix/client/v3/keys/query") {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, "{}")
	}))
	defer server.Close()
	ctx := t.Context()
	disk, err := cache.Open(filepath.Join(t.TempDir(), "cache.db"), 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	s, err := NewService(config.Dirs{Data: t.TempDir()}, zerolog.Nop(), state.NewStore(), disk, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.serverCaps.Loaded = true
	uri := id.ContentURI{Homeserver: "example.org", FileID: "avatar"}
	acc := &database.Account{UserID: inviteSelf, DeviceID: "DEVICE", HomeserverURL: server.URL, NextBatch: "old", AvatarURL: uri}
	if err := s.client.DB.Account.Put(ctx, acc); err != nil {
		t.Fatal(err)
	}
	if err := disk.PutMedia(ctx, avatarCacheKey(uri.CUString(), 96), "image/png", encodeTestPNG(t, 96, 96)); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadLocal(ctx); err != nil {
		t.Fatal(err)
	}
	a := s.CurrentSignIn()
	if !a.Current() || a.PeekAvatar(uri.CUString(), 96) != nil {
		t.Fatal("restore read an unmeasured portrait")
	}
	if img, err := a.FetchAvatar(ctx, uri.CUString(), 96); err != nil || img == nil {
		t.Fatal("disk entry not available on demand", err)
	}
}

func TestAvatarCannotCrossSignIn(t *testing.T) {
	const uri id.ContentURIString = "mxc://example.org/avatar"
	ref := avatarRef(uri, 43)
	if ref.Use != MediaAvatar || ref.MXC != uri || ref.Size != 43 || ref.File != nil || ref.ThumbFile != nil {
		t.Fatal("avatar must request only the advertised URI and edge")
	}
	started := make(chan struct{})
	release := make(chan struct{})
	transportCanceled := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	raw := encodeTestPNG(t, 43, 43)
	s, _ := tzTestService(t, http.NotFound, nil)
	s.media = newServedMediaManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_matrix/client/v1/media/thumbnail/example.org/avatar" {
			t.Errorf("unexpected media path %s", r.URL.Path)
		}
		close(started)
		select {
		case <-r.Context().Done():
			close(transportCanceled)
		case <-release:
			_, _ = w.Write(raw)
		}
	})
	acc := &database.Account{UserID: s.client.Client.UserID, DeviceID: "DEVICE"}
	s.storeLocalAccount(acc)
	a := s.CurrentSignIn()
	done := make(chan error, 1)
	go func() {
		img, err := a.FetchAvatar(t.Context(), uri, 43)
		if img != nil {
			t.Error("late pixels reached the old caller")
		}
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("fetch not started")
	}
	s.publishAccount(func(st *state.Store) { st.Account.LoggedIn = false })
	s.media = NewMediaManager(nil, nil)
	want := &MediaImage{Still: raw}
	s.media.storeMem(ref.request().memKey, want)
	s.storeLocalAccount(acc)
	select {
	case err := <-done:
		if !errors.Is(err, ErrNotLoggedIn) {
			t.Fatalf("late fetch: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("revoked observer still waiting for pixels")
	}
	select {
	case <-transportCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("shared transfer outlived the sign-in")
	}
	unblock()
	if a.PeekAvatar(uri, 43) != nil || s.CurrentSignIn().PeekAvatar(uri, 43) != want {
		t.Fatal("cache hit crossed generations")
	}
	if img, err := a.FetchAvatar(t.Context(), uri, 43); img != nil || !errors.Is(err, ErrNotLoggedIn) {
		t.Fatal("revoked fetch followed replacement cache")
	}
	s.endSignIn(true)
}

type signInTransport func(*http.Request) (*http.Response, error)

func (send signInTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return send(r)
}

func TestPortraitFlightLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cli, err := mautrix.NewClient("https://example.invalid", inviteSelf, "synthetic")
		if err != nil {
			t.Fatal(err)
		}
		m := NewMediaManager(&fakeMediaSession{cli: cli}, nil)
		s := &Service{store: state.NewStore(), client: &hicli.HiClient{Client: cli}, media: m}
		defer s.endSignIn(true)
		acc := &database.Account{UserID: inviteSelf, DeviceID: "DEVICE"}
		s.storeLocalAccount(acc)
		a := s.CurrentSignIn()
		raw := encodeTestPNG(t, 30, 30)
		var calls, canceled int
		release := make(chan struct{})
		m.httpClient.Transport = signInTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			select {
			case <-r.Context().Done():
				canceled++
				return nil, r.Context().Err()
			case <-release:
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw)), Header: http.Header{"Content-Type": {"image/png"}}}, nil
			}
		})
		const shared id.ContentURIString = "mxc://example.org/shared"
		const retry id.ContentURIString = "mxc://example.org/retry"
		fetch := func(ctx context.Context, generation *SignIn, uri id.ContentURIString) <-chan error {
			done := make(chan error, 1)
			go func() {
				img, err := generation.FetchAvatar(ctx, uri, 30)
				if (img == nil) != (err != nil) {
					t.Error("inconsistent portrait result")
				}
				done <- err
			}()
			synctest.Wait()
			return done
		}
		cell, leave := context.WithCancel(t.Context())
		defer leave()
		first := fetch(cell, a, shared)
		second := fetch(t.Context(), a, shared)
		leave()
		synctest.Wait()
		if !errors.Is(<-first, context.Canceled) || len(second) != 0 || calls != 1 || canceled != 0 {
			t.Fatalf("one observer left: calls=%d canceled=%d", calls, canceled)
		}
		close(release)
		if err := <-second; err != nil || a.PeekAvatar(shared, 30) == nil {
			t.Fatal("remaining observer", err)
		}
		synctest.Wait()
		release = make(chan struct{})
		last := fetch(t.Context(), a, retry)
		s.publishAccount(func(st *state.Store) { st.Account.LoggedIn = false })
		s.storeLocalAccount(acc)
		synctest.Wait()
		if !errors.Is(<-last, ErrNotLoggedIn) || calls != 2 || canceled != 1 {
			t.Fatalf("sign-out: calls=%d canceled=%d", calls, canceled)
		}
		next := fetch(t.Context(), s.CurrentSignIn(), retry)
		close(release)
		if err := <-next; err != nil || calls != 3 {
			t.Fatalf("replacement inherited a flight or backoff: %v, calls=%d", err, calls)
		}
	})
}

func TestDiscoveryBoundToSignIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const space id.RoomID = "!a:test"
		cli, err := mautrix.NewClient("https://example.invalid", inviteSelf, "synthetic")
		if err != nil {
			t.Fatal(err)
		}
		var calls, canceled int
		cli.Client = &http.Client{Transport: signInTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				<-r.Context().Done()
				canceled++
				return nil, r.Context().Err()
			}
			body := bytes.NewBufferString(`{"rooms":[{"room_id":"!a:test","room_type":"m.space","children_state":[]}]}`)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body), Header: http.Header{"Content-Type": {"application/json"}}}, nil
		})}
		st := state.NewStore()
		st.Rooms[space] = &state.Room{ID: space, IsSpace: true}
		var changes int
		s := &Service{store: st, client: &hicli.HiClient{Client: cli}, onChange: func() { changes++ }}
		defer s.endSignIn(true)
		acc := &database.Account{UserID: inviteSelf, DeviceID: "DEVICE"}
		phase := func() state.DiscoveryPhase {
			return st.RoomList(state.RoomScope{Kind: state.ScopeSpace, SpaceID: space}, state.RoomFilter{}, state.RoomOrderActivity).Discovery
		}
		s.storeLocalAccount(acc)
		a := s.CurrentSignIn()
		a.Discover(space, false)
		synctest.Wait()
		if calls != 1 || phase() != state.DiscoveryLoading {
			t.Fatal("missing initial discovery")
		}
		s.publishAccount(func(st *state.Store) { st.Account.LoggedIn = false })
		s.storeLocalAccount(acc)
		a.Discover(space, true)
		synctest.Wait()
		if calls != 1 || canceled != 1 || changes != 1 || phase() != state.DiscoveryIdle {
			t.Fatalf("stale discovery: calls=%d canceled=%d changes=%d phase=%v", calls, canceled, changes, phase())
		}
		s.CurrentSignIn().Discover(space, false)
		synctest.Wait()
		if calls != 2 || changes != 3 || phase() != state.DiscoveryLoaded {
			t.Fatalf("replacement: calls=%d changes=%d phase=%v", calls, changes, phase())
		}
	})
}
