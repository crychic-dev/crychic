// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"crychic/internal/cache"
	"crychic/internal/matrix/mxmedia"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/attachment"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

func TestClearTransientMediaFailures(t *testing.T) {
	t.Parallel()
	mm := New(nil, nil)
	gen0 := mm.RetryGeneration()
	mm.recordTransientFailure("offline")
	mm.markFailed("missing", permanentBackoff)
	mm.recordDownloadFailure("rate-limited", mediaFetchResult{status: http.StatusTooManyRequests, hasRetryAfter: true, backoff: 30 * time.Second})
	mm.markExternalFailed("external")
	mm.ClearTransientFailures()
	if mm.RetryGeneration() <= gen0 {
		t.Errorf("RetryGeneration = %d, want > %d", mm.RetryGeneration(), gen0)
	}
	if _, ok := mm.failed["offline"]; ok {
		t.Error("a failure from a dropped connection survived recovery")
	}
	for _, key := range []string{"missing", "rate-limited", "external"} {
		if _, ok := mm.failed[key]; !ok {
			t.Errorf("%s media was retried after recovery before its backoff", key)
		}
	}
}

type refreshingMediaSession struct {
	baseURL   string
	token     atomic.Value
	refreshes atomic.Int32
}

func (s *refreshingMediaSession) Session() (string, string, bool) {
	tok, _ := s.token.Load().(string)
	return s.baseURL, tok, tok != ""
}

func (s *refreshingMediaSession) UploadMedia(context.Context, *mautrix.ReqUploadMedia) (*mautrix.RespMediaUpload, error) {
	return nil, nil
}

func (s *refreshingMediaSession) RefreshToken(_ context.Context, failedToken string) (string, bool) {
	if tok, _ := s.token.Load().(string); tok != "" && tok != failedToken {
		return tok, true
	}
	s.refreshes.Add(1)
	s.token.Store("fresh-token")
	return "fresh-token", true
}

func TestFetchRetriesAfterTokenRefreshOn401(t *testing.T) {
	t.Parallel()
	pngBytes := encodeTestPNG(t, 4, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fresh-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	sess := &refreshingMediaSession{baseURL: srv.URL}
	sess.token.Store("expired-token")
	mm := New(sess, nil)

	mi, err := mm.Fetch(context.Background(), mxmedia.Ref{MXC: "mxc://example.org/pic", Use: mxmedia.Inline, Size: mxmedia.InlineImageMaxEdge})
	if err != nil {
		t.Fatalf("Fetch after 401 refresh failed: %v", err)
	}
	if mi == nil || !bytes.Equal(mi.Still, pngBytes) {
		t.Fatalf("unexpected image result: %+v", mi)
	}
	if got := sess.refreshes.Load(); got != 1 {
		t.Fatalf("RefreshToken calls = %d, want 1", got)
	}
}

func TestDownloadToFileRetriesAfterTokenRefreshOn401(t *testing.T) {
	t.Parallel()
	payload := []byte("downloaded media payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fresh-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	sess := &refreshingMediaSession{baseURL: srv.URL}
	sess.token.Store("expired-token")
	mm := New(sess, nil)

	var dst bytes.Buffer
	if err := mm.downloadToFile(context.Background(), srv.URL+"/file", "expired-token", nil, &dst, 0, int64(len(payload)), nil); err != nil {
		t.Fatalf("downloadToFile after 401 refresh failed: %v", err)
	}
	if !bytes.Equal(dst.Bytes(), payload) {
		t.Fatalf("downloaded = %q, want %q", dst.Bytes(), payload)
	}
	if got := sess.refreshes.Load(); got != 1 {
		t.Fatalf("RefreshToken calls = %d, want 1", got)
	}
}

func TestFetchEncryptedInlineRetriesFullImageWhenThumbFails(t *testing.T) {
	t.Parallel()
	pngBytes := encodeTestPNG(t, 4, 4)
	cipher := bytes.Clone(pngBytes)
	enc := attachment.NewEncryptedFile()
	enc.EncryptInPlace(cipher)

	fullMXC := id.ContentURIString("mxc://example.org/full")
	thumbMXC := id.ContentURIString("mxc://example.org/thumb")
	rawFull, err := json.Marshal(event.EncryptedFileInfo{EncryptedFile: *enc, URL: fullMXC})
	if err != nil {
		t.Fatal(err)
	}
	fullFile := new(event.EncryptedFileInfo)
	if err := json.Unmarshal(rawFull, fullFile); err != nil {
		t.Fatal(err)
	}
	thumbFile := &event.EncryptedFileInfo{EncryptedFile: *enc, URL: thumbMXC}

	var thumbs, originals atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/thumb") {
			thumbs.Add(1)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if originals.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(cipher)
	}))
	defer srv.Close()

	sess := &refreshingMediaSession{baseURL: srv.URL}
	sess.token.Store("fresh-token")
	mm := New(sess, nil)

	ref := mxmedia.Ref{
		MXC:       fullMXC,
		File:      fullFile,
		MIME:      "image/png",
		Use:       mxmedia.Inline,
		Size:      mxmedia.InlineImageMaxEdge,
		ThumbMXC:  thumbMXC,
		ThumbFile: thumbFile,
		ThumbMIME: "image/jpeg",
	}
	if _, err := mm.Fetch(t.Context(), ref); err == nil {
		t.Fatal("expected missing thumbnail and unavailable original")
	}
	if delay, retry := mm.RetryAfter(ref); !retry || delay <= 0 {
		t.Fatalf("original retry = (%v, %v)", delay, retry)
	}
	mm.ClearTransientFailures()
	if delay, _ := mm.RetryAfter(ref); delay != 0 {
		t.Fatalf("missing thumbnail blocked recovered original for %v", delay)
	}
	mi, err := mm.Fetch(t.Context(), ref)
	if thumbs.Load() != 1 || originals.Load() != 2 {
		t.Fatalf("requests: thumbnail %d, original %d", thumbs.Load(), originals.Load())
	}
	if err != nil {
		t.Fatalf("Fetch with failing thumb failed: %v", err)
	}
	if mi == nil || !bytes.Equal(mi.Still, pngBytes) {
		t.Fatalf("unexpected fallback image: %+v", mi)
	}
	if got := mm.Peek(ref); got != mi {
		t.Fatalf("Peek(ref) = %v, want cached fallback %v", got, mi)
	}
}

func TestEscalatingTransientBackoffAndClearFailure(t *testing.T) {
	t.Parallel()
	var status atomic.Int32
	status.Store(http.StatusBadGateway)
	var hits atomic.Int32
	pngBytes := encodeTestPNG(t, 4, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if code := int(status.Load()); code != http.StatusOK {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	sess := &refreshingMediaSession{baseURL: srv.URL}
	sess.token.Store("token")
	mm := New(sess, nil)
	ref := mxmedia.Ref{MXC: "mxc://example.org/flaky", MIME: "image/png", Use: mxmedia.Inline, Size: mxmedia.InlineImageMaxEdge}
	key := requestFor(ref).memKey

	if _, err := mm.Fetch(context.Background(), ref); err == nil {
		t.Fatal("expected 502 fetch to fail")
	}
	wait1, ok := mm.RetryAfter(ref)
	if !ok || wait1 <= 0 || wait1 > transientRetryBackoffs[0] {
		t.Fatalf("first RetryAfter = (%v, %v), want (0, %v]", wait1, ok, transientRetryBackoffs[0])
	}

	// Expire first backoff -> second failure escalates to transientRetryBackoffs[1].
	mm.mu.Lock()
	f := mm.failed[key]
	f.retryAfter = time.Now().Add(-time.Second)
	mm.failed[key] = f
	mm.mu.Unlock()
	if _, err := mm.Fetch(context.Background(), ref); err == nil {
		t.Fatal("expected second 502 fetch to fail")
	}
	wait2, ok := mm.RetryAfter(ref)
	if !ok || wait2 <= transientRetryBackoffs[0] || wait2 > transientRetryBackoffs[1] {
		t.Fatalf("second RetryAfter = (%v, %v), want (%v, %v]", wait2, ok, transientRetryBackoffs[0], transientRetryBackoffs[1])
	}

	// Connection recovery clears 5xx transient failures and resets attempts.
	mm.ClearTransientFailures()
	if _, ok := mm.RetryAfter(ref); ok {
		t.Fatal("5xx failure survived ClearTransientFailures")
	}
	// Permanent 404 is not auto-retried, but explicit ClearFailure retries immediately.
	status.Store(http.StatusNotFound)
	if _, err := mm.Fetch(context.Background(), ref); err == nil {
		t.Fatal("expected 404 fetch to fail")
	}
	if _, ok := mm.RetryAfter(ref); ok {
		t.Fatal("404 should not report retryable")
	}
	status.Store(http.StatusOK)
	mm.ClearFailure(ref)
	mi, err := mm.Fetch(context.Background(), ref)
	if err != nil || mi == nil || !bytes.Equal(mi.Still, pngBytes) {
		t.Fatalf("Fetch after ClearFailure = (%+v, %v), want PNG", mi, err)
	}
}

func TestOriginalDownloadHealsFailedThumbnailFromLocalCache(t *testing.T) {
	t.Parallel()
	store, err := cache.Open(filepath.Join(t.TempDir(), "cache.db"), 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	pngBytes := encodeTestPNG(t, 16, 12)
	var thumbHits, dlHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/thumbnail/") {
			thumbHits.Add(1)
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		dlHits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	sess := &refreshingMediaSession{baseURL: srv.URL}
	sess.token.Store("token")
	mm := New(sess, store)
	var notified atomic.Int32
	mm.SetOnRetryAvailable(func() { notified.Add(1) })

	mxc := id.ContentURIString("mxc://example.org/heal-thumb")
	inlineRef := mxmedia.Ref{MXC: mxc, MIME: "image/png", Use: mxmedia.Inline, Size: mxmedia.InlineImageMaxEdge, Pixels: true}
	origRef := mxmedia.Ref{MXC: mxc, MIME: "image/png", Use: mxmedia.Original}

	if _, err := mm.Fetch(context.Background(), inlineRef); err == nil {
		t.Fatal("expected thumbnail 502 to fail")
	}
	if thumbHits.Load() != 1 {
		t.Fatalf("thumbHits = %d, want 1", thumbHits.Load())
	}
	genBefore := mm.RetryGeneration()

	// Opening lightbox fetches Original -> caches original blob and heals failed thumbnail.
	if mi, err := mm.Fetch(context.Background(), origRef); err != nil || mi == nil || mi.RGBA == nil {
		t.Fatalf("Original fetch = (%+v, %v), want decoded RGBA", mi, err)
	}
	if mm.RetryGeneration() <= genBefore || notified.Load() == 0 {
		t.Fatalf("RetryGeneration = %d (before %d), notified = %d; want retry signal", mm.RetryGeneration(), genBefore, notified.Load())
	}
	if _, ok := mm.RetryAfter(inlineRef); ok {
		t.Fatal("failed thumbnail entry was not cleared by original download")
	}

	// Retrying inline thumbnail now resolves locally from cached original without hitting /thumbnail.
	mi, err := mm.Fetch(context.Background(), inlineRef)
	if err != nil || mi == nil {
		t.Fatalf("Inline fetch after Original = (%+v, %v), want image", mi, err)
	}
	if thumbHits.Load() != 1 {
		t.Fatalf("thumbHits after local heal = %d, want 1 (no extra network call)", thumbHits.Load())
	}
	if dlHits.Load() != 1 {
		t.Fatalf("dlHits = %d, want 1", dlHits.Load())
	}
}

func TestMediaSlotTimeoutRetriesButCallerCancellationDoesNot(t *testing.T) {
	t.Parallel()
	pngBytes := encodeTestPNG(t, 4, 4)
	var hits atomic.Int32
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(pngBytes)
	}))
	defer hs.Close()
	for _, slot := range []string{"download", "decode"} {
		t.Run(slot, func(t *testing.T) {
			mgr := New(ReadOnlySession(hs.URL, "token"), nil)
			ref := mxmedia.Ref{MXC: "mxc://example.org/thumb", Use: mxmedia.Inline, Pixels: true, Size: 64}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := mgr.Fetch(ctx, ref); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled fetch: %v", err)
			}
			if _, ok := mgr.RetryAfter(ref); ok {
				t.Fatal("caller cancellation recorded a failure")
			}
			sem := &mgr.sem
			if slot == "decode" {
				sem = &mgr.decodeSem
			}
			*sem = make(chan struct{}, 1)
			*sem <- struct{}{}
			req := requestFor(ref)
			req.timeout = 250 * time.Millisecond
			before := hits.Load()
			if _, err := mgr.fetch(t.Context(), req); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("waiting for slot: %v", err)
			}
			<-*sem
			if delay, ok := mgr.RetryAfter(ref); !ok || delay <= 0 || delay > transientRetryBackoffs[0] {
				t.Fatalf("slot retry = (%v, %t)", delay, ok)
			}
			if slot == "download" && hits.Load() != before {
				t.Fatal("blocked download reached server")
			}
			if slot == "decode" && hits.Load() != before+1 {
				t.Fatal("decode test never downloaded the image")
			}
			mgr.ClearTransientFailures()
			if img, err := mgr.Fetch(t.Context(), ref); err != nil || img.RGBA == nil {
				t.Fatalf("after recovery: %v", err)
			}
		})
	}
}

func TestExternalMediaSlotTimeoutUsesExternalBackoff(t *testing.T) {
	t.Parallel()
	m := New(nil, nil)
	m.sem = make(chan struct{})
	const url = "https://example.org/avatar.png"
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	if _, err := m.loadExternal(ctx, externalMediaKey(url), url); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting for slot: %v", err)
	}
	m.ClearTransientFailures()
	if delay := m.ExternalRetryAfter(url); delay <= 0 || delay > externalRetryBackoffs[0] {
		t.Fatalf("external retry delay = %v", delay)
	}
}
