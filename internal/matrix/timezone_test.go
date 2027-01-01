// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"crychic/internal/hicli"
	"crychic/internal/hicli/database"
	"crychic/internal/matrix/lru"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func profileTestClient(cli *mautrix.Client) *hicli.HiClient {
	hi := &hicli.HiClient{Client: cli, Account: &database.Account{UserID: cli.UserID}}
	hi.API = &hicli.JSONAPI{HiClient: hi}
	return hi
}

func tzTestService(t *testing.T, handler http.HandlerFunc, versions *mautrix.RespVersions) (*Service, *state.Store) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cli, err := mautrix.NewClient(srv.URL, "@alice:example.org", "token")
	if err != nil {
		t.Fatal(err)
	}
	cli.SpecVersions = versions
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.UserID = "@alice:example.org"
		s.Account.LoggedIn = true
	})
	svc := &Service{
		roomState: testRoomState(nil),
		client:    profileTestClient(cli),
		store:     st,
	}
	return svc, st
}

func TestGetUserTimeZoneCacheAndValidation(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.EscapedPath() {
		case "/_matrix/client/v3/profile/@bob:example.org":
			_, _ = io.WriteString(w, `{"displayname":"Bob","m.tz":"Asia/Tokyo"}`)
		case "/_matrix/client/v3/profile/@bad:example.org":
			_, _ = io.WriteString(w, `{"displayname":"Bad","m.tz":"Mars/Olympus"}`)
		case "/_matrix/client/v3/profile/@num:example.org":
			_, _ = io.WriteString(w, `{"displayname":"Num","m.tz":42}`)
		case "/_matrix/client/v3/profile/@none:example.org":
			_, _ = io.WriteString(w, `{"displayname":"None"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"errcode":"M_NOT_FOUND","error":"Not found"}`)
		}
	}, nil)

	tz, err := svc.GetUserTimeZone(context.Background(), "@bob:example.org")
	if err != nil || tz != "Asia/Tokyo" {
		t.Fatalf("GetUserTimeZone(bob) = %q, %v; want Asia/Tokyo, nil", tz, err)
	}
	// Second call hits the in-memory cache without another HTTP request.
	tz2, err := svc.GetUserTimeZone(context.Background(), "@bob:example.org")
	if err != nil || tz2 != "Asia/Tokyo" {
		t.Fatalf("cached GetUserTimeZone(bob) = %q, %v; want Asia/Tokyo, nil", tz2, err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit for cached profile, got %d", hits.Load())
	}

	// GetUserDetails reads cached timezone synchronously.
	details := svc.GetUserDetails(context.Background(), "@bob:example.org", "")
	if details == nil || details.TimeZone != "Asia/Tokyo" {
		t.Fatalf("GetUserDetails(bob).TimeZone = %+v, want Asia/Tokyo", details)
	}

	// Invalid, non-string, and absent m.tz values are ignored without error.
	for _, uid := range []id.UserID{"@bad:example.org", "@num:example.org", "@none:example.org"} {
		got, err := svc.GetUserTimeZone(context.Background(), uid)
		if err != nil || got != "" {
			t.Fatalf("GetUserTimeZone(%s) = %q, %v; want empty, nil", uid, got, err)
		}
	}

	// Expire Bob cache entry and verify a fresh fetch happens.
	bob, _ := svc.profiles.profiles.Get("@bob:example.org")
	svc.profiles.profiles = lru.NewTTL[id.UserID, userProfile](userProfileCacheMax, time.Nanosecond)
	svc.profiles.profiles.Put("@bob:example.org", bob, 0)

	before := hits.Load()
	if _, err := svc.GetUserTimeZone(context.Background(), "@bob:example.org"); err != nil {
		t.Fatalf("expired refetch failed: %v", err)
	}
	if hits.Load() != before+1 {
		t.Fatalf("expected refetch after TTL expiry: before=%d after=%d", before, hits.Load())
	}
}

func TestOwnTimeZoneGetSetDelete(t *testing.T) {
	t.Parallel()
	var lastMethod, lastPath string
	var lastBody map[string]any
	currentTZ := "Europe/London"

	v116 := &mautrix.RespVersions{
		Versions: []mautrix.SpecVersion{mautrix.SpecV116},
	}
	svc, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastPath = r.URL.EscapedPath()
		body, _ := io.ReadAll(r.Body)
		lastBody = nil
		if len(body) > 0 {
			_ = json.Unmarshal(body, &lastBody)
		}
		switch {
		case r.Method == http.MethodGet && lastPath == "/_matrix/client/v3/profile/@alice:example.org":
			if currentTZ != "" {
				_, _ = io.WriteString(w, `{"displayname":"Alice","m.tz":"`+currentTZ+`"}`)
			} else {
				_, _ = io.WriteString(w, `{"displayname":"Alice"}`)
			}
		case r.Method == http.MethodPut && lastPath == "/_matrix/client/v3/profile/@alice:example.org/m.tz":
			currentTZ, _ = lastBody["m.tz"].(string)
			_, _ = io.WriteString(w, "{}")
		case r.Method == http.MethodDelete && lastPath == "/_matrix/client/v3/profile/@alice:example.org/m.tz":
			currentTZ = ""
			_, _ = io.WriteString(w, "{}")
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"errcode":"M_UNRECOGNIZED","error":"Unrecognized"}`)
		}
	}, v116)

	// GET own timezone updates state store.
	got, err := svc.GetOwnTimeZone(context.Background())
	if err != nil || got != "Europe/London" {
		t.Fatalf("GetOwnTimeZone = %q, %v; want Europe/London, nil", got, err)
	}
	st.WithRLock(func(s *state.Store) {
		if s.Account.TimeZone != "Europe/London" {
			t.Fatalf("store Account.TimeZone = %q, want Europe/London", s.Account.TimeZone)
		}
	})

	// Reject invalid timezone client-side before making an HTTP request.
	lastMethod = ""
	if err := svc.SetOwnTimeZone(context.Background(), "Invalid/Zone"); !errors.Is(err, mxmodel.ErrInvalidTimeZone) {
		t.Fatalf("SetOwnTimeZone(invalid) err = %v, want ErrInvalidTimeZone", err)
	}
	if lastMethod != "" {
		t.Fatalf("invalid timezone should not hit network, got %s %s", lastMethod, lastPath)
	}

	// PUT valid timezone (with surrounding whitespace trimmed).
	if err := svc.SetOwnTimeZone(context.Background(), "  Asia/Tokyo  "); err != nil {
		t.Fatalf("SetOwnTimeZone(Asia/Tokyo) failed: %v", err)
	}
	if lastMethod != http.MethodPut || lastPath != "/_matrix/client/v3/profile/@alice:example.org/m.tz" || lastBody["m.tz"] != "Asia/Tokyo" {
		t.Fatalf("PUT request mismatch: %s %s %v", lastMethod, lastPath, lastBody)
	}
	st.WithRLock(func(s *state.Store) {
		if s.Account.TimeZone != "Asia/Tokyo" {
			t.Fatalf("store Account.TimeZone after PUT = %q, want Asia/Tokyo", s.Account.TimeZone)
		}
	})

	// DELETE clears timezone when passing empty/whitespace string.
	if err := svc.SetOwnTimeZone(context.Background(), "   "); err != nil {
		t.Fatalf("SetOwnTimeZone(empty) failed: %v", err)
	}
	if lastMethod != http.MethodDelete || lastPath != "/_matrix/client/v3/profile/@alice:example.org/m.tz" {
		t.Fatalf("DELETE request mismatch: %s %s", lastMethod, lastPath)
	}
	st.WithRLock(func(s *state.Store) {
		if s.Account.TimeZone != "" {
			t.Fatalf("store Account.TimeZone after DELETE = %q, want empty", s.Account.TimeZone)
		}
	})
}

func TestSetOwnTimeZoneUnstableMSC4133Endpoint(t *testing.T) {
	t.Parallel()
	var gotPath string
	unstable := &mautrix.RespVersions{
		Versions:         []mautrix.SpecVersion{mautrix.SpecV115},
		UnstableFeatures: map[string]bool{"uk.tcpip.msc4133": true},
	}
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.Method + " " + r.URL.EscapedPath()
		_, _ = io.WriteString(w, "{}")
	}, unstable)

	if err := svc.SetOwnTimeZone(context.Background(), "UTC"); err != nil {
		t.Fatalf("SetOwnTimeZone(UTC) failed: %v", err)
	}
	want := "PUT /_matrix/client/unstable/uk.tcpip.msc4133/profile/@alice:example.org/m.tz"
	if gotPath != want {
		t.Fatalf("request = %q, want %q", gotPath, want)
	}
}

func TestTimeZoneErrorClassification(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		status      int
		body        string
		unsupported bool
	}{
		{"unrecognized 404", http.StatusNotFound, `{"errcode":"M_UNRECOGNIZED","error":"Unrecognized request"}`, true},
		{"unrecognized 405", http.StatusMethodNotAllowed, `{"errcode":"M_UNRECOGNIZED","error":"Unrecognized request"}`, true},
		{"bare 404", http.StatusNotFound, "Not Found", true},
		{"bare 405", http.StatusMethodNotAllowed, "Method Not Allowed", true},
		{"forbidden passes through", http.StatusForbidden, `{"errcode":"M_FORBIDDEN","error":"Profile modification is not permitted"}`, false},
		{"not found with errcode passes through", http.StatusNotFound, `{"errcode":"M_NOT_FOUND","error":"User not found"}`, false},
		{"rate limited passes through", http.StatusTooManyRequests, `{"errcode":"M_LIMIT_EXCEEDED","error":"Too many requests"}`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}, nil)
			err := svc.SetOwnTimeZone(context.Background(), "Europe/London")
			if got := errors.Is(err, mxmodel.ErrTimeZoneUnsupported); got != tt.unsupported {
				t.Fatalf("unsupported = %v (err=%v), want %v", got, err, tt.unsupported)
			}
			if !tt.unsupported && err == nil {
				t.Fatal("expected homeserver error to pass through")
			}
		})
	}
}
