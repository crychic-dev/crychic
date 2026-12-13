// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

// The database includes rooms never mounted in this process. Use timeline
// order, not sender clocks or just the last rendered main message.
func (a *SignIn) latestIncoming(ctx context.Context, room id.RoomID, main bool) (id.EventID, time.Time, error) {
	var eventID id.EventID
	var stamp int64
	err := a.db.QueryRowContext(ctx, `SELECT e.event_id,e.timestamp FROM timeline t
		JOIN event e ON e.rowid=t.event_rowid AND e.room_id=t.room_id
		WHERE t.room_id=? AND e.event_id GLOB '$?*' AND e.sender<>? AND e.sender<>''
		AND (?=0 OR COALESCE(e.relation_type,'')<>'m.thread')
		ORDER BY t.rowid DESC LIMIT 1`, room, a.user, main).Scan(&eventID, &stamp)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, nil
	}
	return eventID, time.UnixMilli(stamp), err
}

// MarkRoom is the explicit whole-room operation, never the viewport adapter.
func (a *SignIn) MarkRoom(parent context.Context, m *state.RoomMark) error {
	if !a.Current() || m == nil || a.db == nil {
		return context.Canceled
	}
	ctx, cancel := context.WithCancel(mautrix.WithMaxRetries(parent, 0))
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	s := a.service
	current := func() bool { return ctx.Err() == nil && a.Current() && m.Current(s.store) }
	if !current() {
		return context.Canceled
	}
	room := m.Room()
	var main id.EventID
	var stamp time.Time
	if !m.Unread() {
		latest, _, err := a.latestIncoming(ctx, room, false)
		if err != nil {
			return err
		}
		if latest == "" && m.HasCounts() {
			return errors.New("no receipt target for unread room")
		}
		if latest != "" {
			main, stamp, err = a.latestIncoming(ctx, room, true)
			if err != nil {
				return err
			}
			if !current() {
				return context.Canceled
			}
			body := mautrix.ReqSetReadMarkers{FullyRead: latest}
			if s.readReceiptType() == event.ReceiptTypeReadPrivate {
				body.ReadPrivate = latest
			} else {
				body.Read = latest
			}
			if err := a.client.SetReadMarkers(ctx, room, &body); err != nil {
				return err
			}
		}
	}
	if !current() {
		return context.Canceled
	}
	if err := a.client.SetRoomAccountData(ctx, room, event.AccountDataMarkedUnread.Type, &event.MarkedUnreadEventContent{Unread: m.Unread()}); err != nil {
		return err
	}
	var applied bool
	s.store.WithLock(func(st *state.Store) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if ctx.Err() != nil || !a.verifiedLocked(st) || !m.CurrentLocked(st) {
			return
		}
		if m.ApplyLocked(st, main, stamp) {
			s.QueueReadPosition(room, st.ReadPositions[room], true)
		}
		applied = true
	})
	if !applied {
		return context.Canceled
	}
	s.notify()
	return nil
}
