// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/config"
	"pingwink/internal/state"
)

func seedUnreadRoom(t *testing.T, s *Service) {
	t.Helper()
	s.store.WithLock(func(st *state.Store) {
		st.DropTimelinesLocked(paginateRoom)
		st.ReadPositions[paginateRoom] = state.ReadPosition{ScrollAnchorID: "$first", ScrollAnchorOffset: -6}
	})
	for i, e := range []id.EventID{"$main", "$thread", "~pending", "$own"} {
		m := &database.Event{RoomID: paginateRoom, ID: e, Sender: "@bob:test", Type: "m.room.message", Timestamp: jsontime.UM(time.Unix(int64(100-i), 0)), Content: json.RawMessage(`{"msgtype":"m.text","body":"text"}`), Unsigned: json.RawMessage("{}")}
		if e == "$thread" {
			m.RelatesTo, m.RelationType = "$main", event.RelThread
		}
		if e == "$own" {
			m.Sender = inviteSelf
		}
		row, err := s.client.DB.Event.Upsert(t.Context(), m)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.sqlDB.ExecContext(t.Context(), "INSERT INTO timeline (room_id,event_rowid) VALUES (?,?)", paginateRoom, row); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRoomMark(t *testing.T) {
	calls := make(chan receiptCall, 8)
	s := receiptService(t, func(w http.ResponseWriter, c receiptCall) { calls <- c; _, _ = w.Write([]byte("{}")) })
	seedUnreadRoom(t, s)
	s.prefs.Update(func(p *config.Preferences) { p.PrivateReadReceipts = true })
	a := s.CurrentSignIn()
	for _, unread := range []bool{false, true} {
		if s.store.PrepareRoomMark(paginateRoom, !unread) != nil {
			t.Fatal("stale toggle")
		}
		m := s.store.PrepareRoomMark(paginateRoom, unread)
		if err := a.MarkRoom(t.Context(), m); err != nil {
			t.Fatal(err)
		}
		if !unread {
			c := receiveCall(t, calls)
			if c.path != "POST /_matrix/client/v3/rooms/!p:example.org/read_markers" || len(c.body) != 2 || c.body["m.fully_read"] != "$thread" || c.body["m.read.private"] != "$thread" {
				t.Fatal(c)
			}
		}
		c := receiveCall(t, calls)
		if c.path != "PUT /_matrix/client/v3/user/"+string(inviteSelf)+"/rooms/!p:example.org/account_data/m.marked_unread" || len(c.body) != 1 || c.body["unread"] != unread || len(calls) != 0 {
			t.Fatal(c)
		}
		s.store.WithRLock(func(st *state.Store) {
			u := st.UnreadStateLocked(paginateRoom)
			if u.Counts != (state.UnreadCounts{}) || u.Marked != unread || len(st.ThreadUnread[paginateRoom]) != 0 || len(st.Timelines[paginateRoom]) != 0 {
				t.Fatal(u)
			}
		})
		s.FlushReadPositions()
		all, err := loadReadPositionsDB(t.Context(), s.sqlDB)
		pos := all[paginateRoom]
		if err != nil || pos.EventID != "$main" || pos.ScrollAnchorID != "$first" || pos.ScrollAnchorOffset != -6 {
			t.Fatal(err, pos)
		}
	}
}

func TestHeldRoomMark(t *testing.T) {
	for _, mode := range []string{"arrival", "rejoin", "replacement", "logout", "failure", "anchor"} {
		t.Run(mode, func(t *testing.T) {
			calls := make(chan receiptCall, 4)
			release := make(chan struct{})
			s := receiptService(t, func(w http.ResponseWriter, c receiptCall) {
				calls <- c
				<-release
				if mode == "failure" {
					w.WriteHeader(http.StatusForbidden)
				}
				_, _ = w.Write([]byte("{}"))
			})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			seedUnreadRoom(t, s)
			a := s.CurrentSignIn()
			m := s.store.PrepareRoomMark(paginateRoom, false)
			result := make(chan error, 1)
			go func() { result <- a.MarkRoom(t.Context(), m) }()
			c := receiveCall(t, calls)
			if c.body["m.read"] != "$thread" {
				t.Fatal(c)
			}
			switch mode {
			case "logout":
				s.endSignIn(false)
			case "replacement":
				if s.store.PrepareRoomMark(paginateRoom, false) == nil {
					t.Fatal("no replacement")
				}
			case "rejoin":
				s.store.WithLock(func(st *state.Store) { st.DropTimelinesLocked(paginateRoom) })
			case "arrival":
				s.store.WithLock(func(st *state.Store) { st.Rooms[paginateRoom].UnreadMessages++ })
			case "anchor":
				s.store.WithLock(func(st *state.Store) { st.SetScrollAnchorLocked(paginateRoom, "$new", 8) })
			}
			close(release)
			err := <-result
			if mode == "anchor" {
				if err != nil || len(calls) != 1 {
					t.Fatal(err, len(calls))
				}
				s.store.WithRLock(func(st *state.Store) {
					if p := st.ReadPositions[paginateRoom]; p.ScrollAnchorID != "$new" || p.ScrollAnchorOffset != 8 || p.EventID != "$main" {
						t.Fatal(p)
					}
				})
				return
			}
			if err == nil || mode != "failure" && !errors.Is(err, context.Canceled) || len(calls) != 0 {
				t.Fatal(err, len(calls))
			}
			s.store.WithRLock(func(st *state.Store) {
				if !st.Rooms[paginateRoom].IsUnread() || len(st.ThreadUnread[paginateRoom]) != 2 || st.ReadPositions[paginateRoom].EventID != "" {
					t.Fatal("stale local write")
				}
			})
		})
	}
}
