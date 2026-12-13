// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"testing"
	"time"

	"maunium.net/go/mautrix/id"
)

func TestHistoryMerge(t *testing.T) {
	const room id.RoomID = "!garden:test"
	s := NewStore()
	s.WithLock(func(st *Store) {
		st.Timelines[room] = []*Message{
			{RoomID: room, TimelineRowID: 4, EventID: "$fresh", Body: "new"},
			{RoomID: room, EventID: "~mine", TransactionID: "tx", Sender: "@me:test", IsPending: true},
		}
		page := []*Message{
			{RoomID: room, TimelineRowID: 4, EventID: "$fresh", Body: "old"},
			{RoomID: room, TimelineRowID: -1, EventID: "$other", TransactionID: "tx", Sender: "@other:test"},
			{RoomID: room, TimelineRowID: -2, EventID: "$first"},
			{RoomID: room, TimelineRowID: -2, EventID: "$first"},
			{RoomID: room, TimelineRowID: -3, EventID: "$reply", ThreadRoot: "$root"},
			{RoomID: "!other:test", TimelineRowID: -4, EventID: "$foreign"},
		}
		OrderHistoryPage(page, false)
		st.MergeHistoryLocked(TimelineTarget{Room: room}, page)
		got := st.Timelines[room]
		if len(got) != 4 || got[0].EventID != "$first" || got[1].EventID != "$other" || got[2].Body != "new" || got[3].EventID != "~mine" {
			t.Fatal("replacement or leak", got)
		}
		st.MergeHistoryLocked(TimelineTarget{Room: room}, []*Message{{RoomID: room, TimelineRowID: 5, EventID: "$mine", TransactionID: "tx", Sender: "@me:test"}})
		if got := st.Timelines[room]; len(got) != 4 || got[3].EventID != "$mine" || st.TimelineRev[room] != 2 {
			t.Fatal("lost confirmation")
		}
		thread := st.OpenThreadLocked(room, "$fresh")
		thread.Messages[0].Timestamp = time.Unix(5, 0)
		thread.Messages = append(thread.Messages, nil)
		page = []*Message{
			{RoomID: room, ThreadRoot: "$fresh", EventID: "$later", Timestamp: time.Unix(2, 0)},
			{RoomID: room, ThreadRoot: "$fresh", EventID: "$earlier", Timestamp: time.Unix(1, 0)},
			{RoomID: room, ThreadRoot: "$other", EventID: "$wrong"},
		}
		OrderHistoryPage(page, true)
		st.MergeHistoryLocked(TimelineTarget{Room: room, Thread: "$fresh"}, page)
		if len(thread.Messages) != 3 || thread.Messages[0].EventID != "$fresh" || thread.Messages[1].EventID != "$earlier" || len(st.Timelines[room]) != 4 {
			t.Fatal("wrong thread order")
		}
	})
}
