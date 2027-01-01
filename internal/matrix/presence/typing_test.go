// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package presence

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
)

const typingA, typingB = id.RoomID("!a:example.org"), id.RoomID("!b:example.org")

type typingPut struct {
	room   id.RoomID
	typing bool
}

func typingTestClient(t *testing.T, block func(typingPut)) (*Presence, func(...typingPut)) {
	t.Helper()
	puts := make(chan typingPut, 32)
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Typing  bool  `json:"typing"`
			Timeout int64 `json:"timeout"`
		}
		_, path, _ := strings.Cut(r.URL.Path, "/rooms/")
		room, _, found := strings.Cut(path, "/typing/")
		if err := json.UnmarshalRead(r.Body, &body); err != nil || !found || r.Method != http.MethodPut ||
			(body.Typing && body.Timeout != 15000) || (!body.Typing && body.Timeout != 0) {
			t.Errorf("unexpected typing request: %s %s %+v: %v", r.Method, r.URL.Path, body, err)
		}
		put := typingPut{id.RoomID(room), body.Typing}
		puts <- put
		if block != nil {
			block(put)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	s := newTestPresence(t, "http://matrix.example.org", "@alice:example.org", config.PresenceAutomatic, false)
	s.client().Client.Client = srv.Client()
	return s, func(want ...typingPut) {
		t.Helper()
		synctest.Wait()
		var got []typingPut
		for len(puts) > 0 {
			got = append(got, <-puts)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("typing PUTs = %v, want %v", got, want)
		}
	}
}

func TestTypingSourcesAndRenewal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, expect := typingTestClient(t, nil)
		main, thread := mxmodel.TypingSource{PaneID: "main"}, mxmodel.TypingSource{PaneID: "main", Thread: "$thread"}
		s.SetTypingSource(t.Context(), typingA, main, true)
		expect(typingPut{typingA, true})
		s.SetTypingSource(t.Context(), typingA, main, true)
		s.SetTypingSource(t.Context(), typingA, thread, true)
		s.SetTypingSource(t.Context(), typingA, main, false)
		s.SetTypingSource(t.Context(), typingA, main, false)
		expect()
		time.Sleep(typingTimeout - time.Second)
		expect(typingPut{typingA, true})
		s.SetTypingSource(t.Context(), typingA, thread, false)
		expect(typingPut{typingA, false})
		time.Sleep(2 * typingTimeout)
		expect()
	})
}

func TestTypingSerializedPerRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		s, expect := typingTestClient(t, func(put typingPut) {
			if put.room == typingA {
				<-release
			}
		})
		defer close(release)
		s.SetTyping(t.Context(), typingA, true)
		expect(typingPut{typingA, true})
		s.SetTyping(t.Context(), typingA, false)
		s.SetTyping(t.Context(), typingA, true)
		s.SetTyping(t.Context(), typingB, true)
		expect(typingPut{typingB, true})
		s.SetTyping(t.Context(), typingB, false)
		expect(typingPut{typingB, false})
		release <- struct{}{}
		expect(typingPut{typingA, false})
		release <- struct{}{}
		expect(typingPut{typingA, true})
		release <- struct{}{}
		s.SetTyping(t.Context(), typingA, false)
		expect(typingPut{typingA, false})
	})
}

func TestTypingReleaseAndStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, expect := typingTestClient(t, nil)
		s.SetTypingSource(t.Context(), typingA, mxmodel.TypingSource{PaneID: "main"}, true)
		s.SetTypingSource(t.Context(), typingA, mxmodel.TypingSource{PaneID: "second"}, true)
		expect(typingPut{typingA, true})
		s.SetTyping(t.Context(), typingB, true)
		expect(typingPut{typingB, true})
		s.ReleasePane(typingA, "main")
		expect()
		s.ReleasePane(typingA, "second")
		expect(typingPut{typingA, false})
		s.Stop(true)
		expect(typingPut{typingB, false})
		s.SetTyping(t.Context(), typingA, true)
		time.Sleep(2 * typingTimeout)
		expect()
	})
}
