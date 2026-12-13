// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"testing"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

func TestTimelineMembershipAndContent(t *testing.T) {
	const room id.RoomID = "!room:test"
	s := NewStore()
	target := TimelineTarget{Room: room}
	if s.BindTimeline(target) != nil {
		t.Fatal("no membership")
	}
	animated := true
	file := &event.EncryptedFileInfo{}
	msg := &Message{RoomID: room, EventID: "$a", Sender: "@a:test", Body: "before",
		ReplyTo: &ReplyRef{Snippet: "reply"}, Forward: &Forward{RoomName: "Place"}, ServerNotice: &ServerNotice{Type: "test"},
		Reactions: []Reaction{{Count: 1}}, Receipts: []Receipt{{Display: "Alice"}},
		MediaAnimated: &animated, MediaFile: file, MediaThumbFile: file, Location: &Location{Latitude: 10, ThumbFile: file}, LinkPreview: &LinkPreview{Title: "Card", ImageFile: file}}
	install := func(s *Store) {
		s.Account = AccountState{LoggedIn: true, UserID: "@self:test", DeviceID: "ONE"}
		s.Rooms[room] = &Room{ID: room, HistoryStart: HistoryMore}
		s.Timelines[room] = []*Message{nil, {}, {EventID: "$wrong", RoomID: "!other:test"}, msg, msg, {EventID: "$thread", RoomID: room, ThreadRoot: "$a"}}
		s.TimelineRev[room] = 1
	}
	s.WithLock(install)
	v := s.BindTimeline(target)
	snap := v.Snapshot(nil)
	s.WithLock(func(st *Store) {
		if !v.CurrentLocked(st, snap.Stream) || v.CurrentLocked(NewStore(), snap.Stream) {
			t.Fatal("stream authority did not require the owning store")
		}
	})
	if snap.Index.Len() != 1 || snap.Index.At(0).EventID != "$a" || !snap.Older || snap.Newer {
		t.Fatal("bad projection")
	}
	if _, ok := v.Item(snap, 1); ok {
		t.Fatal("read past the index")
	}
	item, ok := v.Item(snap, 0)
	if !ok {
		t.Fatal("valid indexed read failed")
	}
	cp := item.Message
	if cp.MediaFile != nil || cp.MediaThumbFile != nil || cp.Location.ThumbFile != nil || cp.LinkPreview.ImageFile != nil {
		t.Fatal("protected descriptor in presentation")
	}
	cp.Reactions[0].Count = 9
	cp.Receipts[0].Display = "new"
	cp.ReplyTo.Snippet = "new"
	cp.Forward.RoomName = "new"
	cp.ServerNotice.Type = "new"
	cp.Location.Latitude = 20
	cp.LinkPreview.Title = "new"
	*cp.MediaAnimated = false
	if msg.Reactions[0].Count != 1 || msg.Receipts[0].Display != "Alice" || msg.ReplyTo.Snippet != "reply" || msg.Forward.RoomName != "Place" || msg.ServerNotice.Type != "test" || msg.Location.Latitude != 10 || msg.LinkPreview.Title != "Card" || !animated {
		t.Fatal("shared mutable content")
	}
	s.WithLock(func(s *Store) { s.Rooms[room] = &Room{ID: room, Name: "renamed", HistoryStart: HistoryMore} })
	if v.Snapshot(snap) != snap {
		t.Fatal("metadata replacement lost reader")
	}
	s.WithLock(func(s *Store) { s.SetThreadUnreadLocked(room, map[id.EventID]UnreadCounts{"$a": {Messages: 2}}) })
	next := v.Snapshot(snap)
	if next == snap || next.Index != snap.Index {
		t.Fatal("thread summary invalidated event order or went unnoticed")
	}
	if _, ok := v.Item(snap, 0); ok {
		t.Fatal("accepted stale summary revision")
	}
	if item, ok := v.Item(next, 0); !ok || item.Unread.Messages != 2 {
		t.Fatal("missing thread unread")
	}
	s.WithLock(func(s *Store) { msg.Body = "after"; s.TimelineRev[room]++ })
	if v.Matches(next) || !v.Current(next.Stream) {
		t.Fatal("revision confused with stream")
	}
	if _, ok := v.Item(next, 0); ok {
		t.Fatal("read stale revision")
	}
	if item, ok := v.Item(v.Snapshot(next), 0); !ok || item.Message.Body != "after" {
		t.Fatal("stale body")
	}
	s.WithLock(func(s *Store) { s.DropTimelinesLocked(room); install(s) })
	if v.Snapshot(snap) != nil || v.Current(snap.Stream) {
		t.Fatal("rejoined room revived old reader")
	}
	v = s.BindTimeline(target)
	s.Clear()
	s.WithLock(install)
	if v.Snapshot(nil) != nil {
		t.Fatal("clear reused membership")
	}
	v = s.BindTimeline(target)
	s.WithLock(func(s *Store) { s.Account.DeviceID = "TWO" })
	if v.Snapshot(nil) != nil {
		t.Fatal("device replacement retained membership")
	}
}

func TestTimelineTransactionSender(t *testing.T) {
	s := NewStore()
	const room id.RoomID = "!room:test"
	s.WithLock(func(s *Store) {
		s.UpsertMessageLocked(room, &Message{RoomID: room, Sender: "@me:test", EventID: "~mine", TransactionID: "tx", IsPending: true})
		s.UpsertMessageLocked(room, &Message{RoomID: room, Sender: "@other:test", EventID: "$other", TransactionID: "tx"})
		s.UpsertMessageLocked(room, &Message{RoomID: room, Sender: "@me:test", EventID: "$mine", TransactionID: "tx"})
		if len(s.Timelines[room]) != 2 || s.MessageIndexLocked(room, "$mine") < 0 || s.MessageIndexLocked(room, "$other") < 0 || s.MessageIndexLocked(room, "~mine") >= 0 {
			t.Fatal("transaction matched another sender")
		}
	})
}

func TestLastEditableUsesLiveOrExactThread(t *testing.T) {
	const room id.RoomID = "!garden:test"
	const me id.UserID = "@me:test"
	s := NewStore()
	s.WithLock(func(s *Store) {
		s.Account = AccountState{UserID: me, LoggedIn: true}
		s.Rooms[room] = &Room{ID: room}
		s.Timelines[room] = []*Message{
			{RoomID: room, EventID: "$mine", Sender: me, Body: "mine"},
			{RoomID: room, EventID: "$photo", Sender: me, MsgType: "m.image"},
			{RoomID: room, EventID: "$forward", Sender: me, Forward: &Forward{}},
			{RoomID: room, EventID: "~echo", Sender: me},
			{RoomID: room, EventID: "$pending", Sender: me, IsPending: true},
			{RoomID: room, EventID: "$update", Sender: me, IsStatus: true},
			{RoomID: room, EventID: "$redacted", Sender: me, IsRedacted: true},
			{RoomID: room, EventID: "$failed", Sender: me, SendError: "failed"},
			{RoomID: room, EventID: "$other", Sender: "@other:test"},
			nil,
		}
		s.SetFocusedTimelineLocked(room, &FocusedTimeline{TargetEventID: "$past", Messages: []*Message{{RoomID: room, EventID: "$past", Sender: me}}})
		s.OpenThreadLocked(room, "$mine")
	})
	live := s.BindTimeline(TimelineTarget{Room: room})
	thread := s.BindTimeline(TimelineTarget{Room: room, Thread: "$mine"})
	if got, ok := live.LastEditable(); !ok || got != (EditRef{EventID: "$mine", RoomID: room, OrigBody: "mine"}) {
		t.Fatal("wrong live candidate", got)
	}
	if _, ok := thread.LastEditable(); ok {
		t.Fatal("thread tried to edit root")
	}
	s.WithLock(func(s *Store) {
		s.UpsertThreadMessageLocked(room, &Message{RoomID: room, EventID: "$reply", Sender: me, MsgType: "m.emote", ThreadRoot: "$mine"})
	})
	if got, ok := thread.LastEditable(); !ok || got.EventID != "$reply" {
		t.Fatal("thread reply missing")
	}
	s.WithLock(func(s *Store) { s.OpenThreadLocked(room, "$other") })
	if _, ok := thread.LastEditable(); ok {
		t.Fatal("retained closed thread")
	}
	s.WithLock(func(s *Store) { s.DropTimelinesLocked(room) })
	if _, ok := live.LastEditable(); ok {
		t.Fatal("revoked membership")
	}
}

func TestTimelineModes(t *testing.T) {
	s := NewStore()
	const room id.RoomID = "!room:test"
	main := TimelineTarget{Room: room}
	thread := TimelineTarget{Room: room, Thread: "$root"}
	s.WithLock(func(s *Store) {
		s.Account = AccountState{LoggedIn: true, UserID: "@me:test"}
		s.Rooms[room] = &Room{ID: room, HistoryStart: HistoryReached, UnreadMainMessages: 3}
		s.ReadPositions[room] = ReadPosition{ScrollAnchorID: "$root"}
		s.UpsertMessageLocked(room, &Message{RoomID: room, EventID: "$root"})
	})
	v := s.BindTimeline(main)
	live := v.Snapshot(nil)
	if live.Older || live.Newer || live.Unread != 3 || live.Position.ScrollAnchorID != "$root" {
		t.Fatal("live state")
	}
	tv := s.BindTimeline(thread)
	if tv.Snapshot(nil) != nil {
		t.Fatal("closed thread exposed main history")
	}
	s.WithLock(func(s *Store) {
		s.SetFocusedTimelineLocked(room, &FocusedTimeline{TargetEventID: "$past", StartToken: "prev", EndToken: "next", Messages: []*Message{{RoomID: room, EventID: "$past"}}})
		tt := s.OpenThreadLocked(room, "$root")
		tt.NextBatch = "next"
		s.UpsertThreadMessageLocked(room, &Message{RoomID: room, EventID: "$reply", ThreadRoot: "$root"})
		s.ThreadUnread[room] = map[id.EventID]UnreadCounts{"$root": {Messages: 1}}
	})
	focused := v.Snapshot(live)
	if focused.Index.At(0).EventID != "$past" || !focused.Older || !focused.Newer || focused.Unread != 3 || v.Current(live.Stream) {
		t.Fatal("context state")
	}
	replies := tv.Snapshot(nil)
	if replies.Index.Len() != 2 || replies.Position != (ReadPosition{}) || replies.Unread != 1 || !replies.Older || replies.Newer {
		t.Fatal("thread state")
	}
	s.WithLock(func(s *Store) { s.OpenThreadLocked(room, "$other"); s.ClearFocusedTimelineLocked(room) })
	if tv.Snapshot(replies) != nil || tv.Current(replies.Stream) || v.Current(focused.Stream) || v.Snapshot(focused).Index.At(0).EventID != "$root" {
		t.Fatal("old stream accessible")
	}
}
