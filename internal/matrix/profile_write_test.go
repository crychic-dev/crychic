// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"maunium.net/go/mautrix"
)

func TestOwnProfileFieldWriteAndDelete(t *testing.T) {
	ctx := context.Background()
	const owner = "@alice:example.org"
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	var doc map[string]any
	if err := json.Unmarshal([]byte(sableProfileFixture), &doc); err != nil {
		t.Fatal(err)
	}
	var deleted []string
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		base := "/_matrix/client/v3/profile/" + owner
		if r.URL.Path == base && r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(doc)
			return
		}
		key, ok := strings.CutPrefix(r.URL.Path, base+"/")
		if !ok {
			t.Errorf("wrong profile path %s", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		switch r.Method {
		case http.MethodPut:
			var b map[string]any
			err := json.NewDecoder(r.Body).Decode(&b)
			if _, exists := b[key]; err != nil || !exists || len(b) != 1 {
				t.Errorf("unexpected write %s: %v", key, b)
			}
			doc[key] = b[key]
		case http.MethodDelete:
			delete(doc, key)
			deleted = append(deleted, key)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
		_, _ = io.WriteString(w, "{}")
	}, v)
	svc.serverCaps = parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
	draft := UserProfile{Status: "Painting", Bio: "Line 1\n第二行", Pronouns: []PronounSet{{Summary: "她", Language: "zh"}}, Banner: "mxc://images.example.org/new"}
	for _, key := range []ProfileField{ProfileBanner, ProfileStatus, ProfilePronouns, ProfileBio} {
		if _, err := svc.SaveOwnProfileField(ctx, owner, key, draft); err != nil {
			t.Fatalf("write %s: %v", key, err)
		}
		if key == ProfileBanner && doc[string(ProfileStatus)] != "Reading" {
			t.Fatal("banner write published unrelated draft status")
		}
	}
	p, err := svc.RefreshUserProfile(ctx, owner)
	if err != nil || p.Status != draft.Status || p.Bio != draft.Bio || p.Banner != draft.Banner || !slices.Equal(p.Pronouns, draft.Pronouns) {
		t.Fatalf("server round trip: %+v %v", p, err)
	}
	for _, key := range []ProfileField{ProfileBio, ProfileStatus, ProfilePronouns, ProfileBanner} {
		if _, err := svc.SaveOwnProfileField(ctx, owner, key, UserProfile{}); err != nil {
			t.Fatalf("delete %s: %v", key, err)
		}
	}
	if !slices.Equal(deleted, []string{string(legacyCommetBio), string(legacySableBio), string(ProfileBio), string(ProfileStatus), string(ProfilePronouns), string(ProfileBanner)}) {
		t.Fatalf("deleted %v", deleted)
	}
	if doc["com.example.another_client"] == nil || doc["displayname"] != "Global name" || doc["m.tz"] != "Europe/London" {
		t.Fatal("unrelated fields were lost")
	}
}

func TestOwnProfileWriteFailureRetryAndCancel(t *testing.T) {
	ctx := context.Background()
	const uid = "@alice:example.org"
	calls := 0
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, sableProfileFixture)
			return
		}
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"errcode":"M_FORBIDDEN"}`)
			return
		}
		_, _ = io.WriteString(w, "{}")
	}, v)
	draft := UserProfile{Status: "Composing"}
	if _, err := svc.SaveOwnProfileField(ctx, uid, ProfileStatus, draft); !errors.Is(err, ErrProfileUnsupported) {
		t.Fatalf("unknown capabilities: %v", err)
	}
	svc.serverCaps = parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
	if _, err := svc.SaveOwnProfileField(ctx, "@bob:example.org", ProfileStatus, draft); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("other account: %v", err)
	}
	if _, err := svc.SaveOwnProfileField(ctx, uid, ProfileStatus, draft); !errors.Is(err, mautrix.MForbidden) {
		t.Fatalf("rejection: %v", err)
	}
	if p, ok := svc.cachedUserProfile(uid); !ok || p.Status != "Reading" {
		t.Fatalf("failed write changed cache: %+v", p)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.SaveOwnProfileField(c, uid, ProfileStatus, draft); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("canceled: %v, writes %d", err, calls)
	}
	p, err := svc.SaveOwnProfileField(ctx, uid, ProfileStatus, draft)
	if err != nil || p.Status != draft.Status || calls != 2 {
		t.Fatalf("retry: %+v %v, writes %d", p, err, calls)
	}
}
