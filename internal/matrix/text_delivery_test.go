// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix/crypto"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func postingState(t *testing.T, s *Service, typ event.Type, key, content string) {
	t.Helper()
	db := s.client.DB
	e := &database.Event{RoomID: paginateRoom, Sender: inviteSelf, ID: id.EventID("$" + s.client.Client.TxnID()), StateKey: &key,
		Timestamp: jsontime.UnixMilliNow(), Type: typ.Type, Content: json.RawMessage(content), Unsigned: json.RawMessage("{}")}
	row, err := db.Event.Upsert(t.Context(), e)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CurrentState.Set(t.Context(), paginateRoom, typ, key, row, ""); err != nil {
		t.Fatal(err)
	}
}

func postingService(t *testing.T, respond func(http.ResponseWriter, receiptCall)) *Service {
	t.Helper()
	s := receiptService(t, respond)
	postingState(t, s, event.StateMember, string(inviteSelf), `{"membership":"join"}`)
	postingState(t, s, event.StatePowerLevels, "", `{"events_default":0}`)
	return s
}

func TestTextRelations(t *testing.T) {
	calls := make(chan receiptCall, 6)
	var seq int
	s := postingService(t, func(w http.ResponseWriter, c receiptCall) {
		calls <- c
		seq++
		fmt.Fprintf(w, `{"event_id":"$sent%d"}`, seq)
	})
	a := s.CurrentSignIn()
	target := state.TimelineTarget{Room: paginateRoom}
	s.store.WithLock(func(st *state.Store) {
		st.OpenThreadLocked(paginateRoom, "$m9")
		st.UpsertThreadMessageLocked(paginateRoom, &state.Message{RoomID: paginateRoom, ThreadRoot: "$m9", EventID: "$child", Sender: "@bob:test", Timestamp: time.Unix(1800000000, 0)})
		st.ReadPositions[paginateRoom] = state.ReadPosition{EventID: "$m9", ScrollAnchorID: "$m10", ScrollAnchorOffset: -7}
	})
	send := func(text string, reply state.ReplyRef, edit state.EditRef, formatted bool) event.MessageEventContent {
		t.Helper()
		v := s.store.BindTimeline(target)
		dispatch := a.TextDelivery(v, text, formatted, reply, edit)
		if err := dispatch(t.Context(), v, v.Snapshot(nil).Stream); err != nil {
			t.Fatal(err)
		}
		c := receiveCall(t, calls)
		if !strings.HasPrefix(c.path, "PUT /_matrix/client/v3/rooms/!p:example.org/send/m.room.message/hicli-mautrix-go_") {
			t.Fatal(c.path)
		}
		if err := dispatch(t.Context(), v, v.Snapshot(nil).Stream); err == nil || len(calls) != 0 {
			t.Fatal("duplicate confirmed request")
		}
		raw, _ := json.Marshal(c.body)
		var msg event.MessageEventContent
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		return msg
	}
	reply := state.ReplyRef{EventID: "$m10", Sender: "@bob:example.org"}
	msg := send("**hi**", reply, state.EditRef{}, false)
	if msg.Body != "**hi**" || msg.FormattedBody != "" || !msg.Mentions.Has(reply.Sender) || msg.RelatesTo == nil || msg.RelatesTo.InReplyTo.EventID != reply.EventID {
		t.Fatal(msg)
	}
	target.Thread = "$m9"
	msg = send("**hey**", state.ReplyRef{}, state.EditRef{}, true)
	if msg.FormattedBody == "" || msg.RelatesTo == nil || msg.RelatesTo.Type != event.RelThread || msg.RelatesTo.EventID != "$m9" || !msg.RelatesTo.IsFallingBack || msg.RelatesTo.InReplyTo.EventID != "$child" {
		t.Fatal(msg)
	}
	reply = state.ReplyRef{EventID: "$child", Sender: "@bob:test"}
	msg = send("thread", reply, state.EditRef{}, false)
	if msg.RelatesTo == nil || msg.RelatesTo.EventID != "$m9" || msg.RelatesTo.InReplyTo.EventID != "$child" || msg.RelatesTo.IsFallingBack || !msg.Mentions.Has(reply.Sender) {
		t.Fatal(msg)
	}
	edit := state.EditRef{RoomID: paginateRoom, EventID: "$sent3", OrigBody: "thread"}
	prev := &database.Event{RoomID: paginateRoom, Sender: inviteSelf, ID: edit.EventID, Type: event.EventMessage.Type,
		Timestamp: jsontime.UnixMilliNow(), Content: json.RawMessage(`{"body":"thread","msgtype":"m.text","m.mentions":{"user_ids":["@bob:test"]}}`), Unsigned: json.RawMessage("{}")}
	if _, err := a.hi.DB.Event.Upsert(t.Context(), prev); err != nil {
		t.Fatal(err)
	}
	body := "edited @bob:test @eve:test " + string(inviteSelf)
	msg = send(body, state.ReplyRef{}, edit, true)
	if msg.RelatesTo == nil || msg.RelatesTo.Type != event.RelReplace || msg.RelatesTo.EventID != edit.EventID || msg.NewContent == nil || msg.NewContent.Body != body ||
		msg.Mentions.Has(reply.Sender) || !msg.Mentions.Has("@eve:test") || !msg.NewContent.Mentions.Has(reply.Sender) || msg.NewContent.Mentions.Has(inviteSelf) {
		t.Fatal(msg, msg.NewContent, msg.Mentions)
	}
	s.store.WithRLock(func(st *state.Store) {
		thread := st.ThreadTimelines[paginateRoom].Messages
		i := state.MessageIndexInSlice(thread, edit.EventID)
		if i < 0 || thread[i].Body != body || !thread[i].IsEdited || len(thread) != 4 || len(st.Timelines[paginateRoom]) != 3 {
			t.Fatal("missing edit or wrong timeline")
		}
		pos := st.ReadPositions[paginateRoom]
		if pos.EventID != "$m9" || pos.ScrollAnchorOffset != -7 {
			t.Fatal(pos)
		}
	})
}

func TestTextAuthority(t *testing.T) {
	s := postingService(t, func(w http.ResponseWriter, c receiptCall) {
		t.Error("unauthorized delivery", c.path)
		w.WriteHeader(http.StatusForbidden)
	})
	target := state.TimelineTarget{Room: paginateRoom}
	v := s.store.BindTimeline(target)
	stream := v.Snapshot(nil).Stream
	a := s.CurrentSignIn()
	reject := func(text string, reply state.ReplyRef, edit state.EditRef) {
		t.Helper()
		if a.TextDelivery(v, text, true, reply, edit)(t.Context(), v, stream) == nil {
			t.Fatal("accepted", text)
		}
	}
	reject(" ", state.ReplyRef{}, state.EditRef{})
	reject("/invite @bob:test", state.ReplyRef{}, state.EditRef{})
	reject("wrong sender", state.ReplyRef{EventID: "$m10", Sender: "@eve:test"}, state.EditRef{})
	reject("not mine", state.ReplyRef{}, state.EditRef{RoomID: paginateRoom, EventID: "$m10", OrigBody: "msg 10 live"})
	s.store.WithLock(func(st *state.Store) { st.Rooms[paginateRoom].IsEncrypted = true })
	reject("encryption mismatch", state.ReplyRef{}, state.EditRef{})
	s.store.WithLock(func(st *state.Store) {
		st.Rooms[paginateRoom].IsEncrypted = false
		st.Rooms[paginateRoom].IsServerNotice = true
	})
	reject("notice", state.ReplyRef{}, state.EditRef{})
	s.store.WithLock(func(st *state.Store) { st.Rooms[paginateRoom].IsServerNotice = false })
	postingState(t, s, event.StatePowerLevels, "", `{"events":{"m.room.message":90}}`)
	reject("forbidden", state.ReplyRef{}, state.EditRef{})
	postingState(t, s, event.StatePowerLevels, "", "{}")
	postingState(t, s, event.StateMember, string(inviteSelf), `{"membership":"leave"}`)
	reject("left", state.ReplyRef{}, state.EditRef{})
	postingState(t, s, event.StateMember, string(inviteSelf), `{"membership":"join"}`)
	s.store.WithLock(func(st *state.Store) { st.DropTimelinesLocked(paginateRoom) })
	reject("rejoined", state.ReplyRef{}, state.EditRef{})
}

func TestEncryptedTextRetry(t *testing.T) {
	calls := make(chan receiptCall, 4)
	s := postingService(t, func(w http.ResponseWriter, c receiptCall) {
		calls <- c
		if len(calls) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprint(w, "{}")
			return
		}
		fmt.Fprint(w, `{"event_id":"$encrypted"}`)
	})
	ctx := t.Context()
	a := s.CurrentSignIn()
	room, err := a.hi.DB.Room.Get(ctx, paginateRoom)
	if err != nil {
		t.Fatal(err)
	}
	room.EncryptionEvent = &event.EncryptionEventContent{Algorithm: id.AlgorithmMegolmV1}
	if err = a.hi.DB.Room.Update(ctx, room); err != nil {
		t.Fatal(err)
	}
	s.store.WithLock(func(st *state.Store) { st.Rooms[paginateRoom].IsEncrypted = true })
	keys := crypto.NewMemoryStore(nil)
	mach := crypto.NewOlmMachine(a.client, nil, keys, a.hi.ClientStore)
	if err = mach.Load(ctx); err != nil {
		t.Fatal(err)
	}
	session, err := crypto.NewOutboundGroupSession(paginateRoom, room.EncryptionEvent, nil)
	if err != nil {
		t.Fatal(err)
	}
	session.Shared = true
	if err = keys.AddOutboundGroupSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	a.hi.Crypto = mach
	v := s.store.BindTimeline(state.TimelineTarget{Room: paginateRoom})
	stream := v.Snapshot(nil).Stream
	send := a.TextDelivery(v, "never plaintext", true, state.ReplyRef{}, state.EditRef{})
	if err = send(ctx, v, stream); err == nil || len(calls) != 1 {
		t.Fatal("expected one failed attempt", err, len(calls))
	}
	postingState(t, s, event.StatePowerLevels, "", `{"events":{"m.room.encrypted":80}}`)
	if err = send(ctx, v, stream); err == nil || len(calls) != 1 {
		t.Fatal("retried despite revoked permission", err)
	}
	postingState(t, s, event.StatePowerLevels, "", "{}")
	if err = send(ctx, v, stream); err != nil {
		t.Fatal(err)
	}
	first, second := receiveCall(t, calls), receiveCall(t, calls)
	ciphertext, _ := first.body["ciphertext"].(string)
	if ciphertext == "" || first.body["algorithm"] != string(id.AlgorithmMegolmV1) ||
		!strings.Contains(first.path, "/send/m.room.encrypted/") || strings.Contains(fmt.Sprint(first.body), "never plaintext") ||
		second.path != first.path || second.body["ciphertext"] != ciphertext || len(calls) != 0 {
		t.Fatal("invalid encryption or changed transaction")
	}
	s.store.WithRLock(func(st *state.Store) {
		i := st.MessageIndexLocked(paginateRoom, "$encrypted")
		if i < 0 || st.Timelines[paginateRoom][i].Body != "never plaintext" {
			t.Fatal("missing decrypted echo")
		}
	})
}

func TestHeldTextDelivery(t *testing.T) {
	for _, mode := range []string{"sync", "rejoin", "logout", "replaced"} {
		t.Run(mode, func(t *testing.T) {
			calls := make(chan receiptCall, 2)
			done := make(chan error, 1)
			release := make(chan struct{})
			s := postingService(t, func(w http.ResponseWriter, c receiptCall) {
				calls <- c
				<-release
				fmt.Fprint(w, `{"event_id":"$echo"}`)
			})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			a := s.CurrentSignIn()
			v := s.store.BindTimeline(state.TimelineTarget{Room: paginateRoom})
			stream := v.Snapshot(nil).Stream
			send := a.TextDelivery(v, "held", false, state.ReplyRef{}, state.EditRef{})
			go func() { done <- send(t.Context(), v, stream) }()
			receiveCall(t, calls)
			if send(t.Context(), v, stream) == nil {
				t.Fatal("concurrent send")
			}
			switch mode {
			case "sync":
				s.store.WithLock(func(st *state.Store) {
					st.UpsertMessageLocked(paginateRoom, &state.Message{RoomID: paginateRoom, Sender: inviteSelf, EventID: "$echo", Body: "newer"})
				})
			case "rejoin":
				s.store.WithLock(func(st *state.Store) { st.DropTimelinesLocked(paginateRoom) })
			case "logout", "replaced":
				s.endSignIn(false)
				if mode == "replaced" {
					s.publishAccount(func(*state.Store) {})
				}
			}
			close(release)
			select {
			case err := <-done:
				if (mode == "logout" || mode == "replaced") != (err != nil) {
					t.Fatal(mode, err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("delivery stuck")
			}
			s.store.WithRLock(func(st *state.Store) {
				idx := st.MessageIndexLocked(paginateRoom, "$echo")
				if mode == "sync" {
					if idx < 0 || st.Timelines[paginateRoom][idx].Body != "newer" {
						t.Fatal("overwrote sync")
					}
				} else if idx >= 0 {
					t.Fatal("published to another owner")
				}
			})
		})
	}
}
