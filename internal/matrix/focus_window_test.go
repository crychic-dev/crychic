// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func contextMessage(eid string, pos int, relation map[string]any) map[string]any {
	content := map[string]any{"msgtype": "m.text", "body": eid}
	if relation != nil {
		content["m.relates_to"] = relation
	}
	return map[string]any{
		"type": "m.room.message", "event_id": eid, "room_id": paginateRoom,
		"sender": "@bob:example.org", "origin_server_ts": 1700000000000 + 1000*pos, "content": content,
	}
}

func mustOrigin(t *testing.T, s *Service) historyOrigin {
	t.Helper()
	o, err := s.focusOrigin(paginateRoom)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestPrepareHistoryNoPublication(t *testing.T) {
	for _, mode := range []string{"event", "day"} {
		t.Run(mode, func(t *testing.T) {
			arrived, release := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			var lookups, dates, extras, notifications atomic.Int32
			s := newFocusedTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/timestamp_to_event"):
					dates.Add(1)
					_ = json.NewEncoder(w).Encode(map[string]string{"event_id": "$found"})
				case strings.HasSuffix(r.URL.Path, "/context/$found"):
					if lookups.Add(1) == 1 {
						close(arrived)
					}
					<-release
					_ = json.NewEncoder(w).Encode(map[string]any{
						"event":         contextMessage("$found", 5, nil),
						"events_before": []any{contextMessage("$four", 4, nil), contextMessage("$three", 3, nil)},
						"events_after":  []any{contextMessage("$reply", 6, map[string]any{"m.in_reply_to": map[string]string{"event_id": "$missing"}})},
						"start":         "earlier", "end": "later",
					})
				default:
					extras.Add(1)
					http.NotFound(w, r)
				}
			}))
			s.store.WithLock(func(st *state.Store) {
				st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$old"})
				st.SetThreadSummariesLocked(paginateRoom, []id.EventID{"$found"}, map[id.EventID]state.ThreadSummary{"$found": {Count: 9}})
			})
			s.onChange = func() { notifications.Add(1) }
			origin := mustOrigin(t, s)
			check := func() {
				t.Helper()
				if !origin.current() || focusedTarget(s) != "$old" || extras.Load() != 0 || notifications.Load() != 0 {
					t.Fatal("preparation changed stream or started follow-ups", extras.Load(), notifications.Load())
				}
				s.store.WithRLock(func(st *state.Store) {
					if st.Threads[paginateRoom]["$found"].Count != 9 || len(st.Timelines[paginateRoom]) != 2 {
						t.Fatal("prepared context changed summaries or live history")
					}
				})
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.eventCache.GetByID("$found") != nil || len(s.replyFetching) != 0 || len(s.replyMisses) != 0 {
					t.Fatal("unaccepted events or reply work reached shared state")
				}
			}
			var p *PreparedFocus
			var err error
			done := make(chan struct{})
			go func() {
				defer close(done)
				if mode == "day" {
					p, err = origin.account.PrepareDate(t.Context(), origin.view, origin.stream, time.Now())
				} else {
					p, err = origin.account.PrepareFocus(t.Context(), origin.view, origin.stream, "$found", false)
				}
			}()
			select {
			case <-arrived:
			case <-done:
				t.Fatal("context not requested", err)
			case <-time.After(5 * time.Second):
				t.Fatal("context not reached")
			}
			check()
			unblock()
			<-done
			check()
			if err != nil || p == nil || p.target != "$found" || p.window == nil || p.window.StartToken != "earlier" || p.window.EndToken != "later" ||
				len(p.window.Messages) != 4 || p.window.Messages[3].ReplyTo == nil || p.window.Messages[3].ReplyTo.Resolved {
				t.Fatalf("incomplete preparation: %v, %v", p, err)
			}
			for i, want := range []id.EventID{"$three", "$four", "$found", "$reply"} {
				if got := p.window.Messages[i].EventID; got != want {
					t.Fatalf("prepared event %d: %s, want %s", i, got, want)
				}
			}
			if lookups.Load() != 1 || dates.Load() != map[string]int32{"event": 0, "day": 1}[mode] {
				t.Fatal("duplicate request")
			}
			s.store.WithLock(func(st *state.Store) {
				st.SetThreadSummariesLocked(paginateRoom, []id.EventID{"$found"}, map[id.EventID]state.ThreadSummary{"$found": {Count: 10}})
			})
			if event, first := p.Install(); event != "$found" || first || notifications.Load() != 0 || extras.Load() != 0 || !slices.Equal(p.missing, []id.EventID{"$missing"}) {
				t.Fatal("install started work or lost pending replies", event, first, p.missing)
			}
			s.store.WithLock(func(st *state.Store) {
				if st.Threads[paginateRoom]["$found"].Count != 10 {
					t.Fatal("newer summary overwritten")
				}
				st.ClearFocusedTimelineLocked(paginateRoom)
			})
			p.Publish(t.Context())
			if notifications.Load() != 0 || extras.Load() != 0 {
				t.Fatal("published a dismissed result")
			}
		})
	}
}

func TestContextResolution(t *testing.T) {
	for _, tt := range []struct {
		name, relation, want string
		marker, after, first bool
	}{
		{"edit", "m.replace", "$before", false, true, false},
		{"thread", "m.thread", "$before", false, true, false},
		{"hidden-edit", "m.replace", "$after", true, true, true},
		{"hidden-earlier", "m.replace", "$before", true, false, false},
		{"visible", "", "$middle", true, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newFocusedTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasSuffix(r.URL.Path, "/context/$middle") {
					t.Errorf("unexpected context request %q", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				var relation map[string]any
				if tt.relation != "" {
					relation = map[string]any{"rel_type": tt.relation, "event_id": "$before"}
				}
				result := map[string]any{
					"event":         contextMessage("$middle", 2, relation),
					"events_before": []any{contextMessage("$before", 1, nil)},
				}
				if tt.after {
					result["events_after"] = []any{contextMessage("$after", 3, nil)}
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(result)
			}))
			o := mustOrigin(t, s)
			p, err := o.account.PrepareFocus(t.Context(), o.view, o.stream, "$middle", tt.marker)
			if err != nil {
				t.Fatal(err)
			}
			if event, first := p.Install(); string(event) != tt.want || first != tt.first || focusedTarget(s) != event {
				t.Fatal("incorrect target or unread side", event, first)
			}
			if again, _ := p.Install(); again != "" {
				t.Fatal("accepted twice")
			}
		})
	}
}

func TestConditionalFocus(t *testing.T) {
	for _, mode := range []string{"cancel", "login", "rejoin", "verification", "ignored", "transient", "focus", "live", "live-lost", "active"} {
		t.Run(mode, func(t *testing.T) {
			hs := &focusedContextHomeserver{}
			s := newFocusedTestService(t, hs)
			if mode == "live-lost" {
				s.store.WithLock(func(st *state.Store) {
					st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$old"})
				})
			}
			o := mustOrigin(t, s)
			var changes atomic.Int32
			s.onChange = func() {
				// A synchronous observer can take both locks and see the final stream.
				if !s.CurrentSignIn().Current() {
					t.Error("notified stale account")
				}
				_ = focusedTarget(s)
				changes.Add(1)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			target := id.EventID("$m5")
			if mode == "live-lost" {
				target = "$m10"
			}
			p, err := o.account.PrepareFocus(ctx, o.view, o.stream, target, false)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "live-lost" && (focusedTarget(s) != "$old" || hs.contextCalls != 0) {
				t.Fatal("live hit cleared focus or fetched before acceptance")
			}
			switch mode {
			case "cancel":
				cancel()
			case "login":
				s.endSignIn(false)
				s.publishAccount(func(*state.Store) {})
				if o.account.Current() || !s.CurrentSignIn().Current() {
					t.Fatal("no replacement")
				}
			case "rejoin":
				s.store.WithLock(func(st *state.Store) { st.DropTimelinesLocked(paginateRoom) })
				if fresh := mustOrigin(t, s); fresh.stream != o.stream {
					t.Fatal("test needs equal stream numbers")
				}
			case "verification":
				s.store.WithLock(func(st *state.Store) { st.Account.Verified = false })
			case "ignored":
				s.store.WithLock(func(st *state.Store) { s.setIgnoredUsersLocked(st, []id.UserID{"@bob:example.org"}) })
			case "focus", "transient":
				s.store.WithLock(func(st *state.Store) {
					st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$new"})
					if mode == "transient" {
						st.ClearFocusedTimelineLocked(paginateRoom)
					}
				})
			case "live":
				s.store.WithLock(func(st *state.Store) {
					st.UpsertMessageLocked(paginateRoom, &state.Message{EventID: target, RoomID: paginateRoom})
				})
			case "live-lost":
				s.store.WithLock(func(st *state.Store) { delete(st.Timelines, paginateRoom); st.TimelineRev[paginateRoom]++ })
			}
			before := focusedTarget(s)
			event, _ := p.Install()
			if changes.Load() != 0 {
				t.Fatal("reentrant notification")
			}
			p.Publish(t.Context())
			p.Publish(t.Context())
			if mode == "active" || mode == "live" {
				want := target
				if mode == "live" {
					want = ""
				}
				if event != target || changes.Load() != 1 || focusedTarget(s) != want {
					t.Fatal("lost valid result", event, changes.Load(), focusedTarget(s))
				}
				return
			}
			if event != "" || changes.Load() != 0 || focusedTarget(s) != before {
				t.Fatal("obsolete publication", event, changes.Load(), focusedTarget(s))
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.eventCache.GetByID(target) != nil {
				t.Fatal("published obsolete cache entry")
			}
		})
	}
}

func TestDateCancellationBeforeContext(t *testing.T) {
	ready, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var requests atomic.Int32
	s := newFocusedTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			close(ready)
		}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"event_id": "$m5"})
	}))
	o := mustOrigin(t, s)
	done := make(chan error, 1)
	go func() {
		_, err := o.account.PrepareDate(t.Context(), o.view, o.stream, time.Now())
		done <- err
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatal("date was not requested", err)
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	s.store.WithLock(func(st *state.Store) { st.DropTimelinesLocked(paginateRoom) })
	unblock()
	if err := <-done; !errors.Is(err, context.Canceled) || requests.Load() != 1 || focusedTarget(s) != "" {
		t.Fatal("lost origin requested context", err, requests.Load())
	}
}
