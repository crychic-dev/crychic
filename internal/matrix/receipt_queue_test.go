// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/hicli/database"
	"crychic/internal/state"
)

func TestReceiptQueueSerializesAndCoalescesByKey(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var tl timeline
	key := receiptKey{paginateRoom, "$root", event.ReceiptTypeRead}
	started, release := make(chan struct{}), make(chan struct{})
	var sent []id.EventID
	enqueue := func(target id.EventID, seq int64) *receiptJob {
		return tl.queueReceipt(key, roomReadEvent{id: target, pos: database.TimelinePos{Seq: seq}}, func() error {
			sent = append(sent, target)
			if target == "$a" {
				close(started)
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		})
	}
	first := enqueue("$a", 1)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	pending := enqueue("$b", 2)
	tl.clear()
	if pending == first || enqueue("$c", 3) != pending || enqueue("$b", 2) != pending {
		t.Fatal("expected a single pending target")
	}
	for _, k := range []receiptKey{{paginateRoom, "$root", event.ReceiptTypeReadPrivate}, {paginateRoom, "$other", key.typ}, {paginateRoom, "main", key.typ}, {"!another:example.org", key.thread, key.typ}} {
		job := tl.queueReceipt(k, roomReadEvent{id: "$a"}, func() error { return nil })
		if job == nil || job.wait(ctx) != nil {
			t.Fatalf("independent stream blocked: %+v", k)
		}
	}
	close(release)
	if first.wait(ctx) != nil || pending.wait(ctx) != nil || enqueue("$b", 2) != nil || enqueue("$c", 3) != nil || !slices.Equal(sent, []id.EventID{"$a", "$c"}) {
		t.Fatalf("sent = %v", sent)
	}
}

func TestReceiptQueueRetriesFailuresAndForgetsRoom(t *testing.T) {
	t.Parallel()
	var tl timeline
	k := receiptKey{room: paginateRoom, typ: event.ReceiptTypeRead}
	e := roomReadEvent{id: "$target"}
	failed := tl.queueReceipt(k, e, func() error { return context.Canceled })
	if !errors.Is(failed.wait(t.Context()), context.Canceled) {
		t.Fatal("lost send failure")
	}
	for range 2 {
		job := tl.queueReceipt(k, e, func() error { return nil })
		if job == nil || job.wait(t.Context()) != nil {
			t.Fatal("retry suppressed")
		}
		tl.forget(k.room)
	}
}

func TestReceiptQueueThreadReadSurvivesReopen(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const room id.RoomID = "!a:example.org"
	const root id.EventID = "$root"
	requests := make(chan string, 4)
	release := make(chan struct{})
	svc := newHicliTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]string
		if err := json.Unmarshal(body, &payload); err != nil || payload["thread_id"] != string(root) {
			t.Errorf("thread receipt body = %s, %v", body, err)
		}
		requests <- r.URL.Path
		select {
		case <-release:
		case <-ctx.Done():
			return
		}
		_, _ = io.WriteString(w, "{}")
	}))
	db := svc.client.DB
	if err := db.Room.CreateRow(ctx, room); err != nil {
		t.Fatal(err)
	}
	svc.prefs = config.NewAccountPrefsStore(nil, "", config.DefaultAccountPreferences())
	svc.prefs.Save(func(p *config.AccountPreferences) { p.PrivateReadReceipts = true })
	svc.store.WithTrackedLock(func(st *state.Store) {
		st.Account.UserID = inviteSelf
		st.OpenThreadLocked(room, "first", root)
		st.OpenThreadLocked(room, "second", root)
	})
	for i, evt := range []id.EventID{"$a", "$b", "$c"} {
		ts := int64(i+1) * 1000
		row := storeThreadEvent(t, db, evt, "@bob:example.org", root, ts, false)
		if _, err := db.Timeline.Append(ctx, room, []database.EventRowID{row}); err != nil {
			t.Fatal(err)
		}
		svc.store.WithTrackedLock(func(st *state.Store) {
			st.UpsertMessageLocked(room, &state.Message{EventID: evt, ThreadRoot: root, Timestamp: time.UnixMilli(ts)})
		})
	}
	svc.MarkThreadRead(ctx, room, root, "$b") // No threaded receipts before v1.4.
	svc.client.Client.SpecVersions = &mautrix.RespVersions{Versions: []mautrix.SpecVersion{mautrix.SpecV14}}
	wantRequest := func(evt string) {
		t.Helper()
		select {
		case path := <-requests:
			if !strings.HasSuffix(path, "/receipt/m.read.private/"+evt) {
				t.Fatalf("unexpected receipt: %s", path)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	svc.MarkThreadRead(ctx, room, root, "$a")
	wantRequest("$a")
	svc.MarkThreadRead(ctx, room, root, "$b")
	svc.MarkThreadRead(ctx, room, root, "$c")
	svc.MarkThreadRead(ctx, room, root, "$b")
	key := receiptKey{room, string(root), event.ReceiptTypeReadPrivate}
	svc.timeline.lock()
	pending := svc.timeline.receipts[key].pending
	svc.timeline.mu.Unlock()
	close(release)
	if pending == nil || pending.wait(ctx) != nil {
		t.Fatal("newest thread receipt did not complete")
	}
	wantRequest("$c")
	var got id.EventID
	if err := db.QueryRow(ctx, "SELECT event_id FROM receipt WHERE room_id = ? AND user_id = ? AND thread_id = ? AND receipt_type = ?", room, inviteSelf, root, key.typ).Scan(&got); err != nil || got != "$c" {
		t.Fatalf("stored receipt = %s, %v", got, err)
	}
	svc.timeline.forget(room)
	if err := sendThreadReceipt(ctx, db, inviteSelf, key, "$a", func() error { return errors.New("older receipt sent after reopening") }); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 0 {
		t.Fatalf("unexpected extra receipt: %s", <-requests)
	}
}
