// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"io"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestHierarchyKeepsOnlyRootEdgesAcrossPages(t *testing.T) {
	var count atomic.Int32
	svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Path != "/_matrix/client/v1/rooms/!root:e/hierarchy" || q.Get("max_depth") != "1" || q.Get("limit") != "100" || q.Has("suggested_only") {
			t.Error("wrong hierarchy request")
		}
		switch q.Get("from") {
		case "":
			io.WriteString(w, `{"next_batch":"page2","rooms":[
				{"room_id":"!root:e","room_type":"m.space","children_state":[
					{"type":"m.space.child","state_key":"!a:e","content":{"via":["e","hub:8448"]}},
					{"type":"m.space.child","state_key":"!c:e","content":{"via":["e"]}},
					{"type":"m.space.child","state_key":"!x:e","content":{"via":[]}},
					{"type":"m.space.child","state_key":"!bad:e","content":{"via":[" ","bad/path"]}},
					{"type":"m.space.parent","state_key":"!p:e","content":{"via":["e"]}}]},
				{"room_id":"!c:e","room_type":"m.space","children_state":[
					{"type":"m.space.child","state_key":"!nested:e","content":{"via":["e"]}},
					{"type":"m.space.child","state_key":"!a:e","content":{"via":["wrong"]}}]}]}`)
		case "page2":
			io.WriteString(w, `{"rooms":[null,{"room_id":"!nested:e"},{"room_id":"!c:e"},{"room_id":"!a:e","canonical_alias":"#a:e","join_rule":"public"},{"room_id":"!x:e"},{"room_id":"!bad:e"},{"room_id":"!p:e"}]}`)
		default:
			t.Error("unexpected page")
		}
	}, nil)
	got, err := readHierarchy(t.Context(), svc.client.Client, "!root:e")
	if err != nil || len(got) != 2 || count.Load() != 2 {
		t.Fatalf("discovery returned %v, %v; requests %d", got, err, count.Load())
	}
	if got[0].ID != "!c:e" || !got[0].IsSpace || got[0].Name != "!c:e" || got[1].Name != "#a:e" || got[1].JoinRule != "public" || !slices.Equal(got[1].Via, []string{"e", "hub:8448"}) {
		t.Fatalf("summary type, order or routing lost: %+v", got)
	}
}

func TestHierarchyRejectsIncompleteAndRepeatedPages(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		calls          int32
	}{
		{"nil", "null", 1},
		{"missing root", `{"rooms":[{"room_id":"!other:e"}]}`, 1},
		{"cycle", `{"next_batch":"again","rooms":[{"room_id":"!root:e"}]}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count atomic.Int32
			svc, _ := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
				if count.Add(1) > tc.calls {
					w.WriteHeader(400)
					return
				}
				io.WriteString(w, tc.response)
			}, nil)
			got, err := readHierarchy(t.Context(), svc.client.Client, "!root:e")
			if err == nil || got != nil || count.Load() != tc.calls {
				t.Fatalf("expected bounded failure, got %v %v after %d calls", got, err, count.Load())
			}
		})
	}
}

func TestHierarchyPermissionRetryAndCoalescing(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	svc, st := tzTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			w.WriteHeader(403)
			io.WriteString(w, `{"errcode":"M_FORBIDDEN","error":"not allowed"}`)
			return
		}
		io.WriteString(w, `{"rooms":[{"room_id":"!a:e","room_type":"m.space","children_state":[]}]}`)
	}, nil)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	st.Rooms["!a:e"] = &state.Room{ID: "!a:e", IsSpace: true}
	st.Rooms["!r:e"] = &state.Room{ID: "!r:e"}
	scope := state.RoomScope{Kind: state.ScopeSpace, SpaceID: "!a:e"}
	changes := make(chan state.DiscoveryPhase, 8)
	svc.onChange = func() {
		changes <- st.RoomList(scope, state.RoomFilter{}, state.RoomOrderActivity).Discovery
	}
	expect := func(want state.DiscoveryPhase) {
		t.Helper()
		select {
		case got := <-changes:
			if got != want {
				t.Fatalf("phase = %d, want %d", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing discovery notification")
		}
	}
	for _, parent := range []id.RoomID{state.SpaceIDHome, state.SpaceIDDMs, "", "!r:e", "!notjoined:e"} {
		svc.EnsureSpaceHierarchy(parent)
	}
	svc.EnsureSpaceHierarchy("!a:e")
	expect(state.DiscoveryLoading)
	svc.EnsureSpaceHierarchy("!a:e")
	svc.RetrySpaceHierarchy("!a:e")
	close(release)
	expect(state.DiscoveryDenied)
	svc.EnsureSpaceHierarchy("!a:e")
	if len(changes) != 0 {
		t.Fatal("automatic retry after denial")
	}
	svc.RetrySpaceHierarchy("!a:e")
	expect(state.DiscoveryLoading)
	expect(state.DiscoveryLoaded)
	svc.EnsureSpaceHierarchy("!a:e")
	if len(changes) != 0 || calls.Load() != 2 {
		t.Fatalf("expected only two real requests, got %d", calls.Load())
	}
}
