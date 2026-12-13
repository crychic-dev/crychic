// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/liustack/sqlite"
	"go.mau.fi/gomuks/pkg/hicli/database"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func TestDeliveryPreservesReading(t *testing.T) {
	const room id.RoomID = "!place:test"
	const self id.UserID = "@reader:test"
	before := state.ReadPosition{EventID: "$old", ScrollAnchorID: "$held", ScrollAnchorOffset: -13.5}
	for _, source := range []string{"confirmation", "decryption"} {
		t.Run(source, func(t *testing.T) {
			s := newForwardTestService(room)
			s.store = state.NewStore()
			s.store.WithLock(func(st *state.Store) {
				st.Account = state.AccountState{LoggedIn: true, UserID: self}
				st.Rooms[room] = &state.Room{ID: room}
				st.ReadPositions[room] = before
			})
			ev := &database.Event{RowID: 1, TimelineRowID: 1, RoomID: room, ID: "$delayed", Sender: self, Type: "m.room.message", Content: []byte(`{"msgtype":"m.text","body":"late"}`)}
			if source == "decryption" {
				ev.Type, ev.DecryptedType, ev.Decrypted, ev.Content = "m.room.encrypted", ev.Type, ev.Content, nil
				s.ingestDecryptedEvent(room, ev)
			} else {
				s.ingestSingleEvent(room, ev)
			}
			s.store.WithRLock(func(st *state.Store) {
				if got := st.Timelines[room]; len(got) != 1 || got[0].Body != "late" {
					t.Fatal("message not delivered")
				}
				if got := st.ReadPositions[room]; got != before {
					t.Fatalf("delivery rewrote reading: %+v", got)
				}
			})
		})
	}
}

func TestReadingWritesInOrder(t *testing.T) {
	for _, mode := range []string{"flush", "discard", "clear", "stop", "timer"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				db, err := sqlite.Open("file:" + filepath.Join(t.TempDir(), "matrix.db"))
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				if err := ensureReadPositionSchema(t.Context(), db); err != nil {
					t.Fatal(err)
				}
				const room id.RoomID = "!place:test"
				s := &Service{sqlDB: db, store: state.NewStore(), readSaveDebounce: time.Hour}
				db.SetMaxOpenConns(1)
				conn, err := db.Conn(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				before := db.Stats().WaitCount
				s.SetScrollAnchor(room, "$first", -13.5, true)
				synctest.Wait()
				if db.Stats().WaitCount != before+1 {
					t.Error("first save never reached storage")
				}
				if mode == "clear" {
					s.SetScrollAnchor(room, "", 0, false)
				} else {
					s.SetScrollAnchor(room, "$second", 9.25, mode == "flush")
				}
				synctest.Wait()
				if db.Stats().WaitCount != before+1 {
					t.Error("second writer raced first save")
				}
				if mode == "timer" {
					time.Sleep(time.Hour)
					synctest.Wait()
					if db.Stats().WaitCount != before+1 {
						t.Error("timer competed with active writer")
					}
				}
				done := make(chan struct{})
				go func() {
					if mode == "discard" || mode == "stop" {
						s.stopReadPositions(mode == "discard")
					} else {
						s.FlushReadPositions()
					}
					close(done)
				}()
				synctest.Wait()
				select {
				case <-done:
					t.Error("returned before active save finished")
				default:
				}
				if mode == "stop" || mode == "discard" {
					s.QueueReadPosition(room, state.ReadPosition{ScrollAnchorID: "$late"}, true)
					synctest.Wait()
				}
				if err := conn.Close(); err != nil {
					t.Fatal(err)
				}
				<-done
				got, err := loadReadPositionsDB(t.Context(), db)
				if err != nil {
					t.Fatal(err)
				}
				want := state.ReadPosition{ScrollAnchorID: "$second", ScrollAnchorOffset: 9.25}
				switch mode {
				case "clear":
					if _, ok := got[room]; ok {
						t.Fatal("retained obsolete anchor")
					}
					want = state.ReadPosition{}
				case "discard":
					want = state.ReadPosition{ScrollAnchorID: "$first", ScrollAnchorOffset: -13.5}
				}
				if got[room] != want {
					t.Fatalf("stored %+v, want %+v", got[room], want)
				}
			})
		})
	}
}
