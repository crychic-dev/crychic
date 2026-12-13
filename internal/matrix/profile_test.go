// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

const sableProfileFixture = `{
	"displayname":"Global name", "avatar_url":"mxc://example.org/global", "m.tz":"Europe/London",
	"chat.commet.profile_banner":"mxc://example.org/cover_A-1",
	"io.fsky.nyx.pronouns":[{"summary":"she/her","language":"en","grammatical_gender":"feminine"},{"summary":"她","language":"zh"}],
	"gay.fomx.biography":{"m.text":[{"mimetype":"text/html","body":"<b>Hello</b>"},{"mimetype":"text/plain","body":"Hello\nworld"}]},
	"moe.sable.app.bio":"older bio", "chat.commet.profile_bio":{"formatted_body":"legacy bio"},
	"chat.commet.profile_status":"Reading", "com.example.another_client":{"keep":true}
}`

func TestSableProfileFieldsShareTimeZoneCache(t *testing.T) {
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, sableProfileFixture) }, nil)
	ctx := context.Background()
	const uid = "@reader:example.org"
	if p := svc.GetUserDetails(ctx, uid, "").Profile; p.Loaded {
		t.Fatal("profile unexpectedly loaded")
	}
	if _, err := svc.GetUserTimeZone(ctx, uid); err != nil {
		t.Fatal(err)
	}
	d := svc.GetUserDetails(ctx, uid, "")
	p := d.Profile
	if !p.Loaded || p.Status != "Reading" || p.Bio != "Hello\nworld" || p.Banner != "mxc://example.org/cover_A-1" || len(p.Pronouns) != 2 || p.Pronouns[0] != (PronounSet{"she/her", "en", "feminine"}) || len(p.bioKeys) != 3 || d.TimeZone != "Europe/London" {
		t.Fatalf("decoded profile = %+v", p)
	}
	p.Pronouns[0].Summary = "modified copy"
	if svc.GetUserDetails(ctx, uid, "").Profile.Pronouns[0].Summary != "she/her" {
		t.Fatal("caller mutated cached pronouns")
	}
}

func TestProfileGlobalFieldsDoNotReplaceRoomMembership(t *testing.T) {
	const uid = "@reader:example.org"
	svc, store := tzTestService(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, sableProfileFixture) }, nil)
	store.WithLock(func(st *state.Store) {
		st.Members["!one:example.org"] = []state.Member{{UserID: uid, DisplayName: "Room One", AvatarMXC: "mxc://example.org/one", PowerLevel: 50}}
		st.Members["!two:example.org"] = []state.Member{{UserID: uid, DisplayName: "Room Two", AvatarMXC: "mxc://example.org/two"}}
	})
	ctx := context.Background()
	if d := svc.GetUserDetails(ctx, uid, ""); d.DisplayName != uid || d.AvatarMXC != "" {
		t.Fatal("local-only global view borrowed another room's identity")
	}
	if _, err := svc.GetUserProfile(ctx, uid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		room   id.RoomID
		name   string
		avatar id.ContentURIString
		role   bool
	}{{"", "Global name", "mxc://example.org/global", false}, {"!one:example.org", "Room One", "mxc://example.org/one", true}, {"!two:example.org", "Room Two", "mxc://example.org/two", true}} {
		d := svc.GetUserDetails(ctx, uid, tc.room)
		if d.DisplayName != tc.name || d.AvatarMXC != tc.avatar || d.HasRoomRole != tc.role || d.Profile.Status != "Reading" {
			t.Fatalf("room %s: %+v", tc.room, d)
		}
	}
}

func TestProfileReadNewestWinsAndFailureKeepsCache(t *testing.T) {
	const uid = "@bob:example.org"
	var hits atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch hits.Add(1) {
		case 1:
			close(started)
			<-release
			_, _ = io.WriteString(w, `{"chat.commet.profile_status":"stale"}`)
		case 2:
			_, _ = io.WriteString(w, sableProfileFixture)
		case 3:
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"errcode":"M_FORBIDDEN"}`)
		default:
			_, _ = io.WriteString(w, `{}`)
		}
	}, nil)
	ctx := context.Background()
	done := make(chan error, 1)
	go func() { _, err := svc.GetUserProfile(ctx, uid); done <- err }()
	<-started
	p, err := svc.RefreshUserProfile(ctx, uid)
	close(release)
	if err != nil || p.Status != "Reading" {
		t.Fatalf("fresh read: %+v, %v", p, err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("superseded read: %v", err)
	}
	if _, err := svc.RefreshUserProfile(ctx, uid); err == nil {
		t.Fatal("forbidden refresh succeeded")
	}
	p, err = svc.GetUserProfile(ctx, uid)
	if err != nil || p.Status != "Reading" || hits.Load() != 3 {
		t.Fatalf("cached after failure: %+v, %v, %d requests", p, err, hits.Load())
	}
	p, err = svc.RefreshUserProfile(ctx, uid)
	if err != nil || !p.Loaded || p.Status != "" || len(p.Pronouns) != 0 {
		t.Fatalf("empty profile retained old fields: %+v, %v", p, err)
	}
}

func TestProfileSnapshotEquality(t *testing.T) {
	p := UserProfile{Loaded: true, DisplayName: "Kai", Pronouns: []PronounSet{{Summary: "they/them", Language: "en"}}, bioKeys: []ProfileField{legacySableBio}}
	copy := p.clone()
	if !p.Equal(&copy) || p.Equal(nil) || !(*UserProfile)(nil).Equal(nil) {
		t.Fatal("detached or missing snapshots confused")
	}
	copy.Pronouns[0].Language = "de"
	if p.Equal(&copy) {
		t.Fatal("changed metadata suppressed")
	}
	copy = p.clone()
	copy.bioKeys = nil
	if p.Equal(&copy) {
		t.Fatal("legacy deletion state suppressed")
	}
	if (&UserProfile{}).Equal(&UserProfile{Loaded: true}) {
		t.Fatal("unknown equals known empty")
	}
}

func TestOfflineProfileUsesCacheButCannotPublish(t *testing.T) {
	var reads, writes atomic.Int32
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes.Add(1)
		} else if reads.Add(1) == 1 {
			_, _ = io.WriteString(w, sableProfileFixture)
			return
		}
		http.Error(w, "synthetic service unavailable", http.StatusServiceUnavailable)
	}, v)
	svc.serverCaps = parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
	ctx := context.Background()
	const uid = "@alice:example.org"
	old, err := svc.GetUserProfile(ctx, uid)
	if err != nil || old.Status != "Reading" {
		t.Fatal("could not seed cache", err)
	}
	if _, err := svc.SaveProfileEdit(ctx, uid, ProfileStatus, old, UserProfile{Status: "unpublished"}); err == nil {
		t.Fatal("offline edit reported success")
	}
	hits := reads.Load()
	if hits < 2 || writes.Load() != 0 {
		t.Fatal("offline edit bypassed its failed refresh")
	}
	cached, err := svc.GetUserProfile(ctx, uid)
	if err != nil || cached.Status != old.Status || cached.Bio != old.Bio || reads.Load() != hits {
		t.Fatal("lost or changed cached profile while offline")
	}
	if _, err = svc.GetUserProfile(ctx, "@uncached:example.org"); err == nil {
		t.Fatal("uncached remote profile reported as loaded")
	}
}

func TestProfileFieldCompatibility(t *testing.T) {
	if p := parseUserProfile(&mautrix.RespUserProfile{}); !p.Loaded || p.Banner != "" || p.Bio != "" {
		t.Fatalf("known empty profile: %+v", p)
	}
	for _, tc := range []struct {
		extra map[string]any
		bio   string
	}{
		{map[string]any{string(legacyCommetBio): map[string]any{"formatted_body": "<b>Older</b>"}}, "Older"},
		{map[string]any{string(legacySableBio): "Hello", string(legacyCommetBio): "Older"}, "Hello"},
		{map[string]any{string(ProfileBio): map[string]any{"m.text": []any{map[string]any{"mimetype": "text/html", "body": "<i>Fallback</i>"}}}}, "Fallback"},
		{map[string]any{string(ProfileBio): false, string(ProfilePronouns): []any{nil, "bad", map[string]any{"summary": " "}}, string(ProfileBanner): "https://example.org/external", string(ProfileStatus): 42}, ""},
	} {
		p := parseUserProfile(&mautrix.RespUserProfile{Extra: tc.extra})
		if p.Bio != tc.bio || p.Status != "" || p.Banner != "" || len(p.Pronouns) != 0 {
			t.Errorf("decoded %+v, want bio %q and no other extensions", p, tc.bio)
		}
	}
}

func TestExtendedProfilePermissions(t *testing.T) {
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	all := parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
	limited := parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{"m.profile_fields":{"enabled":true,"allowed":["chat.commet.profile_banner"]}}}`), nil, v)
	old := parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, nil)
	for _, field := range []ProfileField{ProfileBanner, ProfileBio, ProfilePronouns, ProfileStatus} {
		if !all.CanSetProfileField(field) || limited.CanSetProfileField(field) != (field == ProfileBanner) || old.CanSetProfileField(field) || defaultServerCapabilities().CanSetProfileField(field) {
			t.Errorf("unexpected permission for %s", field)
		}
	}
}
