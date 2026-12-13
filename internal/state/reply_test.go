// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import "testing"

func TestIndexedReply(t *testing.T) {
	const room = "!garden:test"
	s := NewStore()
	loc := &Message{RoomID: room, EventID: "$location", Sender: "@me:test", Body: "private", MsgType: "m.location", Location: &Location{Description: "the\npark"}, ReplyTo: &ReplyRef{EventID: "$reply"}}
	reply := &Message{RoomID: room, EventID: "$reply", Sender: "@a:test", ReplyTo: &ReplyRef{EventID: "$location", Snippet: "before", Resolved: true}}
	s.WithLock(func(s *Store) {
		s.Account = AccountState{LoggedIn: true, UserID: "@me:test"}
		s.Rooms[room] = &Room{ID: room}
		s.Timelines[room] = []*Message{loc, reply}
	})
	v := s.BindTimeline(TimelineTarget{Room: room})
	check := func(want string) {
		t.Helper()
		item, ok := v.Item(v.Snapshot(nil), 1)
		if !ok {
			t.Fatal("missing item")
		}
		ref := item.Message.ReplyTo
		if ref == nil || ref.Snippet != want || ref.IsRedacted != loc.IsRedacted || ref.Undecryptable != (loc.DecryptionError != "") || want == "" && ref.MsgType != "" || reply.ReplyTo.Snippet != "before" {
			t.Fatal("unsafe or shared preview", ref)
		}
	}
	check("the park")
	s.WithLock(func(s *Store) { loc.DecryptionError = "private error"; s.TimelineRev[room]++ })
	check("")
	s.WithLock(func(s *Store) { loc.IsRedacted = true; loc.DecryptionError = ""; s.TimelineRev[room]++ })
	check("")
}
