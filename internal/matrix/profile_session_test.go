// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"bytes"
	"context"

	"encoding/json"
	"errors"
	"github.com/rs/zerolog"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"pingwink/internal/state"
)

func TestProfileLateResponseCannotRepopulateClearedSession(t *testing.T) {
	for _, method := range []string{"GET", "PUT"} {
		t.Run(method, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
			svc, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == method {
					close(started)
					<-release
				}
				if r.Method == "GET" {
					_, _ = io.WriteString(w, sableProfileFixture)
				} else {
					_, _ = io.WriteString(w, "{}")
				}
			}, v)
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			svc.eventCache = newEventLRU(3)
			svc.roomLRU = newRoomLRU(3)
			svc.serverCaps = parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
			result := make(chan error, 1)
			const uid = "@alice:example.org"
			go func() {
				var err error
				if method == "GET" {
					_, err = svc.RefreshUserProfile(context.Background(), uid)
				} else {
					_, err = svc.SaveOwnProfileField(context.Background(), uid, ProfileStatus, UserProfile{Status: "From old session"})
				}
				result <- err
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("request never started")
			}
			svc.loggingOut.Store(true)
			if _, ok := svc.cachedUserProfile(uid); ok {
				t.Fatal("logout exposed old cached document")
			}
			svc.clearMemoryCaches()
			st.WithLock(func(s *state.Store) { s.Account.UserID = "@other:example.org" })
			svc.loggingOut.Store(false)
			close(release)
			err := <-result
			if err == nil {
				t.Fatal("late operation reported success")
			}
			if p, ok := svc.cachedUserProfile(uid); ok {
				t.Fatalf("late response repopulated cache: %+v", p)
			}
		})
	}
}

func TestProfileDebugLogOmitsFieldContent(t *testing.T) {
	const private = "synthetic-biography-not-for-export"
	var logs bytes.Buffer
	log := zerolog.New(&logs).Level(zerolog.TraceLevel)
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "{}") }, v)
	svc.client.Client.Log = log
	svc.serverCaps = parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
	ctx := log.WithContext(context.Background())
	if _, err := svc.SaveOwnProfileField(ctx, "@alice:example.org", ProfileBio, UserProfile{Bio: private}); err != nil {
		t.Fatal(err)
	}
	log.Debug().Msg("control message")
	if !bytes.Contains(logs.Bytes(), []byte("control message")) || bytes.Contains(logs.Bytes(), []byte(private)) {
		t.Fatal("profile request escaped into diagnostic log or disabled unrelated logging")
	}
}

func TestProfileEditSeesIndependentRemoteChangesAndConflicts(t *testing.T) {
	var writes atomic.Int32
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			_, _ = io.WriteString(w, `{"chat.commet.profile_status":"From phone","chat.commet.profile_banner":"mxc://example.org/remote"}`)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body) != 1 || body[string(ProfileStatus)] != "My edit" {
			t.Error("wrote another public field")
		}
		writes.Add(1)
		_, _ = io.WriteString(w, "{}")
	}, v)
	svc.serverCaps = parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
	ctx := context.Background()
	draft := UserProfile{Status: "My edit"}
	current, err := svc.SaveProfileEdit(ctx, "@alice:example.org", ProfileStatus, UserProfile{Status: "When opened"}, draft)
	if !errors.Is(err, ErrProfileConflict) || current.Status != "From phone" || current.Banner != "mxc://example.org/remote" || writes.Load() != 0 {
		t.Fatalf("conflict: %+v %v", current, err)
	}
	current.Banner = "mxc://example.org/old"
	p, err := svc.SaveProfileEdit(ctx, "@alice:example.org", ProfileStatus, current, draft)
	if err != nil || p.Status != draft.Status || p.Banner != "mxc://example.org/remote" || writes.Load() != 1 {
		t.Fatalf("explicit retry: %+v %v", p, err)
	}
}
