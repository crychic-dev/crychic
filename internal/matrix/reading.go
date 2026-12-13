// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

type readingReceipt struct {
	view   *state.TimelineView
	event  id.EventID
	before state.UnreadCounts
}

// RecordReading commits a measured position on the owner queue. Only a
// deliberate catch-up can schedule a receipt. Never call MarkRoomEnteredRead
// to infer user intent from a newly mounted list.
func (a *SignIn) RecordReading(view *state.TimelineView, snap *state.TimelineSnapshot, p state.Reading) {
	if a == nil || snap == nil {
		return
	}
	o := historyOrigin{a, view, snap.Stream}
	s := a.service
	room := snap.Stream.Room
	var key receiptKey
	if p.End && p.Through != "" {
		key = receiptKey{room: room, typ: s.readReceiptType()}
		key.thread = string(event.ReadReceiptThreadMain)
		if snap.Stream.Thread != "" {
			key.thread = string(snap.Stream.Thread)
		}
	}
	var send *readingReceipt
	var notify bool
	o.commit(func(st *state.Store) {
		changed, advanced, receipt := view.ApplyReadingLocked(st, snap, p)
		if changed {
			s.QueueReadPosition(room, st.ReadPositions[room], p.End)
		}
		notify = advanced
		if !receipt || !s.serverCaps.ThreadedReceipts {
			return
		}
		if prev := a.receipts[key]; prev != nil && prev.event == p.Through && view.SameMembership(prev.view) {
			return
		}
		if a.receipts == nil {
			a.receipts = make(map[receiptKey]*readingReceipt)
		}
		send = &readingReceipt{view, p.Through, st.StreamUnreadLocked(snap.Stream.TimelineTarget)}
		a.receipts[key] = send
	})
	if send != nil {
		go o.sendReading(snap, key, send)
	}
	if notify {
		s.notify()
	}
}

func (o historyOrigin) sendReading(snap *state.TimelineSnapshot, key receiptKey, request *readingReceipt) {
	a := o.account
	s := a.service
	sent := false
	defer func() {
		if sent {
			return
		}
		s.mu.Lock()
		if a.receipts[key] == request {
			delete(a.receipts, key)
		}
		s.mu.Unlock()
	}()
	if !o.current() || !o.view.Matches(snap) || key.typ != s.readReceiptType() {
		return
	}
	s.mu.Lock()
	current := a.receipts[key] == request
	s.mu.Unlock()
	if !current {
		return
	}
	body := map[string]string{"thread_id": key.thread}
	ctx := mautrix.WithMaxRetries(a.ctx, 0)
	if err := a.client.SendReceipt(ctx, key.room, request.event, key.typ, body); err != nil {
		if ctx.Err() == nil {
			s.log.Warn().Err(err).Msg("Failed to send read receipt")
		}
		return
	}
	var changed bool
	o.commit(func(st *state.Store) {
		if a.receipts[key] != request || !o.view.MatchesLocked(st, snap) {
			return
		}
		sent = true
		changed = st.CatchUpLocked(o.stream.TimelineTarget, request.before)
	})
	if changed {
		s.notify()
	}
}
