// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestLiveHistoryPage(t *testing.T) {
	hs := &unrenderedTailHomeserver{reactionOnly: true}
	s := newUnrenderedTailService(t, hs)
	s.publishAccount(func(st *state.Store) {
		st.Account = state.AccountState{UserID: inviteSelf, LoggedIn: true, Verified: true}
		st.DropTimelinesLocked(paginateRoom)
		st.Rooms[paginateRoom].HistoryStart = state.HistoryUnknown
	})
	o := mustOrigin(t, s)
	load := func() *PreparedPage {
		t.Helper()
		p, err := o.account.PrepareHistoryPage(t.Context(), o.view, o.stream, false)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	local := load()
	if !local.start.initial || len(hs.seenFroms()) != 0 || timelineHas(s, paginateNewest) || !local.Install() || !timelineHas(s, paginateNewest) {
		t.Fatal("missing local-only initial result")
	}
	older := load()
	if !slices.Equal(hs.seenFroms(), []string{"t1", "t2"}) || timelineHas(s, paginateOldest) || !older.Install() || older.Install() {
		t.Fatal("filtered page", hs.seenFroms())
	}
	snap := o.view.Snapshot(nil)
	if snap.Initial || snap.Older || snap.Index.Len() != 2 || snap.Index.At(0).EventID != paginateOldest || snap.Index.At(1).EventID != paginateNewest {
		t.Fatal("incomplete history", snap)
	}
	if _, err := o.account.PrepareHistoryPage(t.Context(), o.view, o.stream, false); !errors.Is(err, context.Canceled) {
		t.Fatal("reloaded exhausted page", err)
	}
}

func TestFocusedHistoryPages(t *testing.T) {
	hs := &focusedContextHomeserver{}
	s := newFocusedTestService(t, hs)
	if _, ok := s.FocusMessage(t.Context(), paginateRoom, "$m5"); !ok {
		t.Fatal("no context")
	}
	o := mustOrigin(t, s)
	fetch := func(forward bool) *PreparedPage {
		t.Helper()
		p, err := o.account.PrepareHistoryPage(t.Context(), o.view, o.stream, forward)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	before, after := fetch(false), fetch(true)
	if len(focusedEventIDs(s)) != 5 || !after.Install() || !before.Install() {
		t.Fatal("opposite edges collided")
	}
	want := []id.EventID{"$m1", "$m2", "$m3", "$m4", "$m5", "$m6", "$m7", "$m8", "$m9", "$m10"}
	snap := o.view.Snapshot(nil)
	if got := focusedEventIDs(s); !slices.Equal(got, want) || snap.Older || snap.Newer {
		t.Fatal("missing order, end or live bridge", got)
	}
	if item, ok := o.view.Item(snap, 8); !ok || item.Message.Body != "msg 9 live" {
		t.Fatal("stale overlap")
	}
}

func TestTransparentHistoryPages(t *testing.T) {
	for _, mode := range []string{"forward", "thread", "cycle", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			var mu sync.Mutex
			var calls []string
			s := newFocusedTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				token := q.Get("from")
				mu.Lock()
				calls = append(calls, q.Get("dir")+token)
				num := len(calls)
				mu.Unlock()
				if num > 2 {
					http.Error(w, "loop", 400)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				var chunk []any
				next := "two"
				if token == "two" {
					next = ""
					if mode == "cycle" {
						next = "one"
					} else if mode == "thread" {
						chunk = []any{threadReply("$r1", 3)}
					} else {
						chunk = []any{contextMessage("$other", 7, nil)}
					}
				} else if mode == "duplicate" {
					chunk = []any{contextMessage("$past", 5, nil)}
				} else if mode == "thread" {
					chunk = []any{contextMessage("$unrelated", 1, nil)}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"chunk": chunk, "end": next, "next_batch": next})
			}))
			target := state.TimelineTarget{Room: paginateRoom}
			if mode == "thread" {
				target.Thread = "$troot"
			}
			s.store.WithLock(func(st *state.Store) {
				if mode == "thread" {
					tt := st.OpenThreadLocked(paginateRoom, target.Thread)
					tt.NextBatch = "one"
					return
				}
				st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$past", EndToken: "one", Messages: []*state.Message{{EventID: "$past", RoomID: paginateRoom}}})
			})
			view := s.store.BindTimeline(target)
			snap := view.Snapshot(nil)
			p, err := s.CurrentSignIn().PrepareHistoryPage(t.Context(), view, snap.Stream, mode != "thread")
			if err != nil || !p.Install() {
				t.Fatal("load", err)
			}
			snap = view.Snapshot(snap)
			dir, size := "f", 2
			if mode == "thread" {
				dir, size = "b", 1
			}
			if mode == "cycle" {
				size = 1
			}
			mu.Lock()
			defer mu.Unlock()
			if snap.Older || snap.Newer || snap.Index.Len() != size || !slices.Equal(calls, []string{dir + "one", dir + "two"}) {
				t.Fatal("wrong edge or token", calls, snap)
			}
			if mode == "thread" && (snap.Index.At(0).EventID != "$r1" || timelineHas(s, "$r1")) {
				t.Fatal("wrong thread")
			}
		})
	}
}

func TestInterruptedPageTransport(t *testing.T) {
	arrived := make(chan struct{})
	interrupted := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	s := newFocusedTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(arrived)
		select {
		case <-r.Context().Done():
			close(interrupted)
		case <-release:
		}
	}))
	s.store.WithLock(func(st *state.Store) {
		st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$old", StartToken: "before"})
	})
	o := mustOrigin(t, s)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := o.account.PrepareHistoryPage(ctx, o.view, o.stream, false)
		done <- err
	}()
	select {
	case <-arrived:
	case <-time.After(3 * time.Second):
		t.Fatal("no page")
	}
	s.store.WithLock(func(st *state.Store) {
		st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$old", StartToken: "before", LoadingOlder: true})
	})
	cancel()
	select {
	case <-interrupted:
	case <-time.After(3 * time.Second):
		t.Fatal("transport not canceled")
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !mustOrigin(t, s).view.Snapshot(nil).LoadingOlder {
		t.Fatal("cleared a later page")
	}
}

func TestStaleHistoryPage(t *testing.T) {
	for _, mode := range []string{"cancel", "rejoin", "stream", "token", "loading", "sign-in", "policy"} {
		t.Run(mode, func(t *testing.T) {
			s := newFocusedTestService(t, &focusedContextHomeserver{})
			if _, ok := s.FocusMessage(t.Context(), paginateRoom, "$m5"); !ok {
				t.Fatal("no context")
			}
			o := mustOrigin(t, s)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			p, err := o.account.PrepareHistoryPage(ctx, o.view, o.stream, false)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "sign-in" {
				s.endSignIn(false)
				s.publishAccount(func(*state.Store) {})
			}
			s.store.WithLock(func(st *state.Store) {
				ft := st.FocusedTimelines[paginateRoom]
				switch mode {
				case "cancel":
					cancel()
				case "rejoin":
					st.DropTimelinesLocked(paginateRoom)
				case "stream":
					st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$m5"})
				case "token":
					ft.StartToken = "newer"
				case "loading":
					ft.LoadingOlder = true
				case "policy":
					s.setIgnoredUsersLocked(st, []id.UserID{"@other:test"})
				}
			})
			s.onChange = func() { t.Error("stale notification") }
			if p.Install() {
				t.Fatal("stale install")
			}
			p.Publish(t.Context())
			if slices.Contains(focusedEventIDs(s), "$m1") {
				t.Fatal("visible stale event")
			}
			s.store.WithRLock(func(st *state.Store) {
				if mode == "loading" && !st.FocusedTimelines[paginateRoom].LoadingOlder {
					t.Fatal("cleared successor")
				}
			})
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.eventCache.GetByID("$m1") != nil {
				t.Fatal("cache leak")
			}
		})
	}
}
