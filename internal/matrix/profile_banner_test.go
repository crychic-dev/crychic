// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"maunium.net/go/mautrix"
)

func TestProfileBannerPreparationLimits(t *testing.T) {
	p := filepath.Join(t.TempDir(), "private-location.png")
	put := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(encodeTestPNG(t, 1600, 400))
	got, err := LoadProfileBanner(p)
	if err != nil || got.Rect.Size() != image.Pt(1280, 320) {
		t.Fatalf("expected a 1280×320 landscape, decode error: %v", err)
	}
	put(makeTestGIF(t, 2))
	got, err = LoadProfileBanner(p)
	if err != nil || got.Rect.Size() != image.Pt(2, 2) {
		t.Fatal("animated input didn't produce a bounded still")
	}
	for _, data := range [][]byte{nil, []byte("not a photo"), []byte("<svg/>")} {
		put(data)
		if _, err := LoadProfileBanner(p); err == nil {
			t.Fatal("invalid image accepted")
		}
	}
	for _, width := range []uint32{0, 25_000_000} {
		data := encodeTestPNG(t, 2, 1)
		binary.BigEndian.PutUint32(data[16:20], width)
		binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
		put(data)
		if _, err := LoadProfileBanner(p); err == nil || width > 0 && !errors.Is(err, ErrImageTooLarge) {
			t.Errorf("width %d: %v", width, err)
		}
	}
	if err := os.Truncate(p, maxImageDownloadBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProfileBanner(p); !errors.Is(err, ErrMediaTooLarge) {
		t.Fatal(err)
	}
}

func TestProfileBannerUploadDoesNotCommitProfile(t *testing.T) {
	const uid = "@alice:example.org"
	ctx := context.Background()
	v := &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV116}}
	var attempts int
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = io.WriteString(w, sableProfileFixture)
		case http.MethodPost:
			attempts++
			if r.URL.Query().Get("filename") != "banner.png" || r.Header.Get("Content-Type") != "image/png" {
				t.Error("unexpected upload metadata")
			}
			if _, err := png.Decode(r.Body); err != nil {
				t.Error(err)
			}
			if attempts == 1 {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"errcode":"M_FORBIDDEN"}`)
				return
			}
			_, _ = io.WriteString(w, `{"content_uri":"mxc://example.org/new"}`)
		case http.MethodPut:
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"errcode":"M_FORBIDDEN"}`)
		default:
			t.Errorf("unexpected %s", r.Method)
		}
	}, v)
	svc.serverCaps = parseServerCapabilities(parseCapsJSON(t, `{"capabilities":{}}`), nil, v)
	old, err := svc.GetUserProfile(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	pixels := image.NewRGBA(image.Rect(0, 0, 5, 3))
	if _, err := svc.UploadProfileBanner(ctx, uid, pixels); !errors.Is(err, mautrix.MForbidden) {
		t.Fatalf("failed upload: %v", err)
	}
	if p, _ := svc.cachedUserProfile(uid); p.Banner != old.Banner {
		t.Fatal("failed upload replaced old cover")
	}
	newURI, err := svc.UploadProfileBanner(ctx, uid, pixels)
	if err != nil || newURI != "mxc://example.org/new" {
		t.Fatalf("upload %q: %v", newURI, err)
	}
	if _, err = svc.SaveOwnProfileField(ctx, uid, ProfileBanner, UserProfile{Banner: newURI}); !errors.Is(err, mautrix.MForbidden) {
		t.Fatal("unexpected profile-write result", err)
	}
	if p, _ := svc.cachedUserProfile(uid); p.Banner != old.Banner {
		t.Fatal("failed profile write replaced old cover")
	}
}
