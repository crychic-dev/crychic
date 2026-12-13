// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestDismissPublication(t *testing.T) {
	s := newFocusedTestService(t, &focusedContextHomeserver{})
	changes := 0
	s.onChange = func() { changes++; _ = focusedTarget(s) }
	install := func() historyOrigin {
		s.store.WithLock(func(st *state.Store) {
			st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: "$old"})
		})
		return mustOrigin(t, s)
	}
	first := install()
	second := install()
	if first.account.DismissFocus(first.view, first.stream) != nil || !second.current() {
		t.Fatal("dismissed a replacement session")
	}
	notify := second.account.DismissFocus(second.view, second.stream)
	if notify == nil || changes != 0 || focusedTarget(s) != "" {
		t.Fatal("dismissal was not deferred")
	}
	s.onChange = func() {
		changes++
		notify()
	}
	notify()
	notify()
	third := install()
	stale := third.account.DismissFocus(third.view, third.stream)
	install()
	stale()
	if changes != 1 || focusedTarget(s) != "$old" {
		t.Fatal("duplicate or stale notification", changes)
	}
}

func TestFocusReplyAuthority(t *testing.T) {
	for _, mode := range []string{"accepted", "closed", "replaced", "ignored", "signed-out"} {
		t.Run(mode, func(t *testing.T) {
			requested, release := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			s := newFocusedTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasSuffix(r.URL.Path, "/event/$reply-target") {
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				close(requested)
				<-release
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(contextMessage("$reply-target", 1, nil))
			}))
			msg := &state.Message{RoomID: paginateRoom, EventID: "$reply", ReplyTo: &state.ReplyRef{EventID: "$reply-target"}}
			s.store.WithLock(func(st *state.Store) {
				st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: msg.EventID, Messages: []*state.Message{msg}})
			})
			o := mustOrigin(t, s)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			changes := 0
			s.onChange = func() { changes++; _ = focusedTarget(s) }
			done := make(chan struct{})
			go func() {
				defer close(done)
				o.completeReplies(ctx, []id.EventID{"$reply-target"}, s.ignoredUsers.Load())
			}()
			select {
			case <-requested:
			case <-done:
				t.Fatal("no request")
			case <-time.After(5 * time.Second):
				t.Fatal("reply not requested")
			}
			switch mode {
			case "closed":
				cancel()
			case "replaced":
				s.store.WithLock(func(st *state.Store) {
					st.SetFocusedTimelineLocked(paginateRoom, &state.FocusedTimeline{TargetEventID: msg.EventID, Messages: []*state.Message{msg}})
				})
			case "ignored":
				s.store.WithLock(func(st *state.Store) { s.setIgnoredUsersLocked(st, []id.UserID{"@bob:example.org"}) })
			case "signed-out":
				s.endSignIn(false)
			}
			unblock()
			<-done
			if mode == "accepted" {
				if changes != 1 || !msg.ReplyTo.Resolved || msg.ReplyTo.EventID != "$reply-target" {
					t.Fatal("missing reply", changes, msg.ReplyTo)
				}
			} else if changes != 0 || msg.ReplyTo.Resolved {
				t.Fatal("late reply", changes, msg.ReplyTo)
			}
		})
	}
}
