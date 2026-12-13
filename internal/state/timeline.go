// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"strings"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// TimelineTarget identifies a conversation independently of the path or jump used to reach it.
type TimelineTarget struct {
	Room   id.RoomID
	Thread id.EventID
}

// A token outlives room metadata replacements but not a leave.
type timelineToken struct{ liveSession, mark uint64 }

type TimelineView struct {
	store  *Store
	token  *timelineToken
	target TimelineTarget
	user   id.UserID
	device id.DeviceID
}

func (s *Store) BindTimeline(target TimelineTarget) *TimelineView {
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.Rooms[target.Room]
	if target.Room == "" || room == nil || room.IsSpace || !s.Account.LoggedIn || s.Account.UserID == "" {
		return nil
	}
	token := s.membershipLocked(target.Room)
	return &TimelineView{store: s, token: token, target: target, user: s.Account.UserID, device: s.Account.DeviceID}
}

func (s *Store) membershipLocked(room id.RoomID) *timelineToken {
	if s.timelineTokens == nil {
		s.timelineTokens = make(map[id.RoomID]*timelineToken)
	}
	token := s.timelineTokens[room]
	if token == nil {
		token = &timelineToken{}
		s.timelineTokens[room] = token
	}
	return token
}

func (s *Store) DropTimelinesLocked(room id.RoomID) {
	delete(s.timelineTokens, room)
	delete(s.Timelines, room)
	delete(s.TimelineRev, room)
	delete(s.FocusedTimelines, room)
	delete(s.ThreadTimelines, room)
}

// TimelineStream separates consecutive focused windows or thread openings on the same target.
type TimelineStream struct {
	TimelineTarget
	Session uint64
	Focus   id.EventID
}

type TimelineEntry struct {
	EventID                                  id.EventID
	TransactionID                            string
	Sender                                   id.UserID
	Time                                     time.Time
	Reply, Emote, Status, Call, Pending, Own bool
	slot                                     int
}

type TimelineIndex struct {
	entries      []TimelineEntry
	byID         map[id.EventID]int
	lastIncoming id.EventID
}

func (i *TimelineIndex) Len() int                   { return len(i.entries) }
func (i *TimelineIndex) At(index int) TimelineEntry { return i.entries[index] }
func (i *TimelineIndex) Find(event id.EventID) (int, bool) {
	at, ok := i.byID[event]
	return at, ok
}

type TimelineSnapshot struct {
	Stream                                   TimelineStream
	Revision, ThreadsRevision                uint64
	Older, Newer, LoadingOlder, LoadingNewer bool
	Initial                                  bool
	Position                                 ReadPosition
	Unread                                   int
	LastRead                                 id.EventID
	Index                                    *TimelineIndex
	view                                     *TimelineView
	liveRev                                  uint64
	serverUnread                             int
}

// JoinedLocked checks membership even when a room has no open reader.
func (v *TimelineView) JoinedLocked(s *Store) bool {
	if v == nil || s == nil || v.store != s || v.token == nil {
		return false
	}
	r := s.Rooms[v.target.Room]
	return r != nil && !r.IsSpace && s.timelineTokens[v.target.Room] == v.token && s.Account.LoggedIn && s.Account.UserID == v.user && s.Account.DeviceID == v.device
}

// streamLocked borrows the selected slice only until the lock is released.
func (v *TimelineView) streamLocked() (TimelineSnapshot, []*Message) {
	s := v.store
	room := v.target.Room
	r := s.Rooms[room]
	if !v.JoinedLocked(s) {
		return TimelineSnapshot{}, nil
	}
	snap := TimelineSnapshot{Stream: TimelineStream{TimelineTarget: v.target}, view: v}
	if root := v.target.Thread; root != "" {
		t := s.ThreadTimelines[room]
		if t == nil || t.RootID != root {
			return TimelineSnapshot{}, nil
		}
		snap.Stream.Session = t.Session
		snap.Revision = t.Rev
		snap.Older = t.HistoryStart != HistoryReached && t.NextBatch != ""
		snap.LoadingOlder = t.LoadingOlder
		snap.Unread = s.ThreadUnread[room][root].Messages
		return snap, t.Messages
	}
	snap.Position = s.ReadPositions[room]
	snap.liveRev = s.TimelineRev[room]
	snap.serverUnread = r.UnreadMainMessages
	snap.ThreadsRevision = s.ThreadsRev[room]
	if f := s.FocusedTimelines[room]; f != nil {
		snap.Stream.Session = f.Session
		snap.Stream.Focus = f.TargetEventID
		snap.Revision = f.Rev
		snap.Older = f.HistoryStart != HistoryReached && f.StartToken != ""
		snap.Newer = f.HistoryEnd != HistoryReached && f.EndToken != ""
		snap.LoadingOlder, snap.LoadingNewer = f.LoadingOlder, f.LoadingNewer
		return snap, f.Messages
	}
	snap.Stream.Session = v.token.liveSession
	snap.Revision = snap.liveRev
	snap.Initial = r.HistoryStart == HistoryUnknown
	snap.Older = r.HistoryStart != HistoryReached
	snap.LoadingOlder = r.LoadingOlder
	return snap, s.Timelines[room]
}

// EditableTextBy applies local text editor rules, not remote replacement processing.
func (m *Message) EditableTextBy(user id.UserID) bool {
	if m == nil || user == "" || m.Sender != user || m.EventID == "" || strings.HasPrefix(string(m.EventID), "~") {
		return false
	}
	if !m.AcceptsEdits() || m.IsPending || m.SendError != "" || m.DecryptionError != "" || m.IsStatus || m.ServerNotice != nil {
		return false
	}
	if m.IsSticker || m.Location != nil || m.MediaMXC != "" || m.MediaFile != nil {
		return false
	}
	switch event.MessageType(m.MsgType) {
	case "", event.MsgText, event.MsgEmote, event.MsgNotice:
		return true
	default:
		return false
	}
}

// LastEditable looks in the live conversation, even when the reader is showing a jump.
func (v *TimelineView) LastEditable() (EditRef, bool) {
	s := v.store
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, events := v.streamLocked()
	if snap.view != v {
		return EditRef{}, false
	}
	if v.target.Thread == "" {
		events = s.Timelines[v.target.Room]
	}
	for i := len(events) - 1; i >= 0; i-- {
		m := events[i]
		if m.EditableTextBy(v.user) && m.RoomID == v.target.Room && m.ThreadRoot == v.target.Thread && m.EventID != v.target.Thread {
			return EditRef{RoomID: m.RoomID, EventID: m.EventID, OrigBody: m.Body}, true
		}
	}
	return EditRef{}, false
}

// Current verifies the owner and stream, allowing revisions within a page request.
func (v *TimelineView) Current(stream TimelineStream) bool {
	v.store.mu.RLock()
	defer v.store.mu.RUnlock()
	return v.CurrentLocked(v.store, stream)
}

// CurrentLocked verifies the original membership while the caller holds st's
// read or write lock. Never inspect a view protected by another store's lock.
func (v *TimelineView) CurrentLocked(st *Store, stream TimelineStream) bool {
	if v == nil || st == nil || v.store != st || v.token == nil {
		return false
	}
	now, _ := v.streamLocked()
	return now.view == v && now.Stream == stream
}

// Matches guards observations that depend on the order of events, not only the stream.
func (v *TimelineView) Matches(snap *TimelineSnapshot) bool {
	if snap == nil || snap.view != v {
		return false
	}
	v.store.mu.RLock()
	defer v.store.mu.RUnlock()
	return v.MatchesLocked(v.store, snap)
}

// Snapshot shares the structural index across unrelated changes, including read receipts on other streams.
func (v *TimelineView) Snapshot(prev *TimelineSnapshot) *TimelineSnapshot {
	s := v.store
	s.mu.RLock()
	snap, msgs := v.streamLocked()
	if snap.view == nil {
		s.mu.RUnlock()
		return nil
	}
	same := prev != nil && prev.view == v
	if v.target.Thread == "" {
		if same && prev.liveRev == snap.liveRev && prev.serverUnread == snap.serverUnread && prev.Position.EventID == snap.Position.EventID && prev.Position.Timestamp == snap.Position.Timestamp {
			snap.Unread, snap.LastRead = prev.Unread, prev.LastRead
		} else {
			snap.Unread, snap.LastRead = s.UnreadSummaryLocked(v.target.Room)
		}
	}
	if same && prev.Stream == snap.Stream && prev.Revision == snap.Revision {
		s.mu.RUnlock()
		snap.Index = prev.Index
		if *prev == snap {
			return prev
		}
		return &snap
	}
	entries := make([]TimelineEntry, 0, len(msgs))
	for k, m := range msgs {
		if m == nil || m.EventID == "" || m.RoomID != v.target.Room {
			continue
		}
		if m.ThreadRoot != v.target.Thread && !(v.target.Thread != "" && m.ThreadRoot == "" && m.EventID == v.target.Thread) {
			continue
		}
		entries = append(entries, TimelineEntry{
			EventID: m.EventID, TransactionID: m.TransactionID, Sender: m.Sender, Time: m.Timestamp,
			Reply: m.ReplyTo != nil, Emote: m.MsgType == string(event.MsgEmote) && !m.IsRedacted && m.DecryptionError == "",
			Status: m.IsStatus, Call: m.IsStatus && !m.IsRedacted && m.DecryptionError == "" && m.StatusKind.IsCall(), Pending: m.IsPending, Own: m.Sender == v.user, slot: k,
		})
	}
	s.mu.RUnlock()

	index := &TimelineIndex{entries: entries[:0], byID: make(map[id.EventID]int, len(entries))}
	for _, entry := range entries {
		if _, duplicate := index.byID[entry.EventID]; duplicate {
			continue
		}
		if entry.Incoming() && entry.EventID != v.target.Thread {
			index.lastIncoming = entry.EventID
		}
		index.byID[entry.EventID] = len(index.entries)
		index.entries = append(index.entries, entry)
	}
	snap.Index = index
	return &snap
}

type TimelineItem struct {
	Message *Message
	Thread  ThreadSummary
	Unread  UnreadCounts
}

// Item returns only the content still belonging to this snapshot's indexed event.
func (v *TimelineView) Item(snap *TimelineSnapshot, index int) (TimelineItem, bool) {
	if snap == nil || snap.view != v || index < 0 || index >= snap.Index.Len() {
		return TimelineItem{}, false
	}
	s := v.store
	s.mu.RLock()
	defer s.mu.RUnlock()
	now, msgs := v.streamLocked()
	e := snap.Index.At(index)
	if now.view != v || now.Stream != snap.Stream || now.Revision != snap.Revision || now.ThreadsRevision != snap.ThreadsRevision || e.slot >= len(msgs) {
		return TimelineItem{}, false
	}
	m := msgs[e.slot]
	if m == nil || m.EventID != e.EventID || m.RoomID != v.target.Room {
		return TimelineItem{}, false
	}
	item := TimelineItem{Message: displayMessage(m)}
	// A reply may still hold an earlier version of an edited target. Read
	// just one indexed slot, even for cycles or chains of replies.
	if ref := item.Message.ReplyTo; ref != nil && !ref.IsRedacted {
		if i, ok := snap.Index.Find(ref.EventID); ok {
			target := snap.Index.At(i)
			item.Message.ReplyTo = nil
			if target.Confirmed() && i != index && target.slot < len(msgs) {
				original := msgs[target.slot]
				if original != nil && original.EventID == target.EventID && original.RoomID == v.target.Room {
					item.Message.ReplyTo = ReplyRefFromMessage(original)
				}
			}
		}
	}
	if v.target.Thread == "" {
		item.Thread = s.Threads[v.target.Room][e.EventID]
		item.Unread = s.ThreadUnread[v.target.Room][e.EventID]
	}
	return item, true
}

// Protected media stays at the service boundary; a row receives only display metadata.
func displayMessage(m *Message) *Message {
	cp := detachedCopy(m)
	cp.MediaFile, cp.MediaThumbFile = nil, nil
	if m.MediaAnimated != nil {
		animated := *m.MediaAnimated
		cp.MediaAnimated = &animated
	}
	if m.Location != nil {
		loc := *m.Location
		loc.ThumbFile = nil
		cp.Location = &loc
	}
	if m.LinkPreview != nil {
		preview := *m.LinkPreview
		preview.ImageFile = nil
		cp.LinkPreview = &preview
	}
	if m.Forward != nil {
		forward := *m.Forward
		cp.Forward = &forward
	}
	if m.ServerNotice != nil {
		notice := *m.ServerNotice
		cp.ServerNotice = &notice
	}
	return cp
}
