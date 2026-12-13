// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"database/sql"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func ensureReadPositionSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return nil
	}
	const schema = `
		CREATE TABLE IF NOT EXISTS pingwink_read_positions (
			room_id              TEXT PRIMARY KEY,
			last_read_event      TEXT NOT NULL,
			last_read_ts         INTEGER NOT NULL,
			scroll_anchor_event  TEXT NOT NULL DEFAULT '',
			scroll_anchor_offset REAL NOT NULL DEFAULT 0,
			updated_at           INTEGER NOT NULL
		);
	`
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return err
	}
	return nil
}

func saveReadPositionDB(ctx context.Context, db *sql.DB, roomID id.RoomID, pos state.ReadPosition) error {
	if db == nil || roomID == "" {
		return nil
	}
	if pos.EventID == "" && pos.ScrollAnchorID == "" {
		_, err := db.ExecContext(ctx, "DELETE FROM pingwink_read_positions WHERE room_id = ?", string(roomID))
		return err
	}
	var tsMs int64
	if !pos.Timestamp.IsZero() {
		tsMs = pos.Timestamp.UnixMilli()
	}
	now := time.Now().UnixMilli()
	_, err := db.ExecContext(
		ctx,
		`INSERT INTO pingwink_read_positions (room_id, last_read_event, last_read_ts, scroll_anchor_event, scroll_anchor_offset, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(room_id) DO UPDATE SET
		   last_read_event = excluded.last_read_event,
		   last_read_ts = excluded.last_read_ts,
		   scroll_anchor_event = excluded.scroll_anchor_event,
		   scroll_anchor_offset = excluded.scroll_anchor_offset,
		   updated_at = excluded.updated_at`,
		string(roomID), string(pos.EventID), tsMs, string(pos.ScrollAnchorID), float64(pos.ScrollAnchorOffset), now,
	)
	return err
}

func loadReadPositionsDB(ctx context.Context, db *sql.DB) (map[id.RoomID]state.ReadPosition, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT room_id, last_read_event, last_read_ts, scroll_anchor_event, scroll_anchor_offset FROM pingwink_read_positions`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make(map[id.RoomID]state.ReadPosition)
	for rows.Next() {
		var roomStr, eventStr, anchorStr string
		var tsMs int64
		var anchorOffset float64
		if err := rows.Scan(&roomStr, &eventStr, &tsMs, &anchorStr, &anchorOffset); err != nil {
			return nil, err
		}
		if roomStr == "" || (eventStr == "" && anchorStr == "") {
			continue
		}
		var ts time.Time
		if tsMs > 0 {
			ts = time.UnixMilli(tsMs)
		}
		out[id.RoomID(roomStr)] = state.ReadPosition{
			EventID:            id.EventID(eventStr),
			Timestamp:          ts,
			ScrollAnchorID:     id.EventID(anchorStr),
			ScrollAnchorOffset: float32(anchorOffset),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func clearReadPositionsDB(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return nil
	}
	_, err := db.ExecContext(ctx, `DELETE FROM pingwink_read_positions`)
	return err
}

func (s *Service) ensureReadPositionTable(ctx context.Context) error {
	return ensureReadPositionSchema(ctx, s.sqlDB)
}

func (s *Service) loadReadPositions(ctx context.Context) {
	positions, err := loadReadPositionsDB(ctx, s.sqlDB)
	if err != nil {
		s.log.Warn().Err(err).Msg("Failed to load room read positions")
		return
	}
	if len(positions) == 0 {
		return
	}
	s.store.WithLock(func(st *state.Store) {
		for rid, pos := range positions {
			st.ReadPositions[rid] = pos
		}
	})
}

const defaultReadPosSaveDebounce = 400 * time.Millisecond

// QueueReadPosition schedules a coalesced SQLite write for roomID's read
// position and viewport anchor. When immediate is true, all queued positions
// are flushed asynchronously right away.
func (s *Service) QueueReadPosition(roomID id.RoomID, pos state.ReadPosition, immediate bool) {
	if s == nil || roomID == "" {
		return
	}
	s.readSaveMu.Lock()
	defer s.readSaveMu.Unlock()
	if s.readSavesClosed || s.sqlDB == nil {
		return
	}
	if s.pendingReadPos == nil {
		s.pendingReadPos = make(map[id.RoomID]state.ReadPosition)
	}
	s.pendingReadPos[roomID] = pos
	if immediate {
		s.flushReadLocked()
		return
	}
	if s.readSaveDebouncer == nil {
		s.readSaveDebouncer = newDebouncer(&s.readSaveMu)
	}
	s.readSaveDebouncer.schedule(s.readPosDelayLocked(), func() any { return nil }, func(any) { s.FlushReadPositionsAsync() })
}

// FlushReadPositionsAsync makes the pending batch ready without waiting for I/O.
func (s *Service) FlushReadPositionsAsync() {
	if s == nil {
		return
	}
	s.readSaveMu.Lock()
	s.flushReadLocked()
	s.readSaveMu.Unlock()
}

// FlushReadPositions joins both the current write and any newly flushed batch.
func (s *Service) FlushReadPositions() {
	if s == nil {
		return
	}
	s.readSaveMu.Lock()
	done := s.flushReadLocked()
	s.readSaveMu.Unlock()
	if done != nil {
		<-done
	}
}

// Stop flushes queued data; logout discards it. Neither may replace or close
// the database until the writer registered under readSaveMu has exited.
func (s *Service) stopReadPositions(discard bool) {
	s.readSaveMu.Lock()
	s.readSavesClosed = true
	if discard {
		s.pendingReadPos = nil
	}
	done := s.flushReadLocked()
	s.readSaveMu.Unlock()
	if done != nil {
		<-done
	}
}

// Ownership is reserved before draining. A second flush during I/O only
// makes the coalesced next batch ready; it cannot overtake the first.
func (s *Service) flushReadLocked() <-chan struct{} {
	if s.readSaveDebouncer != nil {
		s.readSaveDebouncer.cancel()
	}
	s.readSaveReady = len(s.pendingReadPos) > 0
	if s.readSaveReady && s.readSaveDone == nil {
		s.readSaveDone = make(chan struct{})
		go s.writeReadPositions()
	}
	return s.readSaveDone
}

func (s *Service) writeReadPositions() {
	s.readSaveMu.Lock()
	for s.readSaveReady {
		batch := s.pendingReadPos
		s.pendingReadPos = nil
		s.readSaveReady = false
		s.readSaveMu.Unlock()
		for room, pos := range batch {
			_ = s.SaveReadPosition(context.Background(), room, pos)
		}
		s.readSaveMu.Lock()
	}
	close(s.readSaveDone)
	s.readSaveDone = nil
	s.readSaveMu.Unlock()
}

// readPosDelayLocked resolves the debounce delay. readSaveMu must be held.
func (s *Service) readPosDelayLocked() time.Duration {
	if s.readSaveDebounce <= 0 {
		return defaultReadPosSaveDebounce
	}
	return s.readSaveDebounce
}

// adoptReadMarkers moves read positions forward to the m.fully_read markers
// in markers, so reading on another device carries over, and queues the
// moved positions for persistence.
func (s *Service) adoptReadMarkers(markers map[id.RoomID]id.EventID) {
	type marker struct {
		roomID  id.RoomID
		eventID id.EventID
		ts      time.Time
	}
	var todo []marker
	s.store.WithRLock(func(st *state.Store) {
		for rid, evID := range markers {
			if st.ReadPositions[rid].EventID == evID {
				continue
			}
			m := marker{roomID: rid, eventID: evID}
			if idx := st.MessageIndexLocked(rid, evID); idx >= 0 {
				m.ts = st.Timelines[rid][idx].Timestamp
			}
			todo = append(todo, m)
		}
	})
	if len(todo) == 0 {
		return
	}
	if s.client != nil && s.client.DB != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		for i := range todo {
			if !todo[i].ts.IsZero() {
				continue
			}
			if ev, err := s.client.DB.Event.GetByID(ctx, todo[i].roomID, todo[i].eventID); err == nil && ev != nil {
				todo[i].ts = ev.Timestamp.Time
			}
		}
		cancel()
	}
	s.store.WithLock(func(st *state.Store) {
		for _, m := range todo {
			if st.AdoptReadMarkerLocked(m.roomID, m.eventID, m.ts) {
				s.QueueReadPosition(m.roomID, st.ReadPositions[m.roomID], false)
			}
		}
	})
}

// SetScrollAnchor updates roomID's viewport scroll anchor in state and queues
// SQLite persistence when it changes.
func (s *Service) SetScrollAnchor(roomID id.RoomID, anchorID id.EventID, offset float32, immediate bool) bool {
	if s == nil || s.store == nil || roomID == "" {
		return false
	}
	var changed bool
	s.store.WithLock(func(st *state.Store) {
		changed = st.SetScrollAnchorLocked(roomID, anchorID, offset)
		if changed {
			s.QueueReadPosition(roomID, st.ReadPositions[roomID], immediate)
		}
	})
	return changed
}

// AdvanceReadPosition advances roomID's read position up to msg, clears room
// unread counters and anchor when atBottom, queues SQLite persistence, and
// sends a Matrix read receipt when caught up.
func (s *Service) AdvanceReadPosition(ctx context.Context, roomID id.RoomID, msg *state.Message, atBottom bool) bool {
	if s == nil || s.store == nil || roomID == "" || msg == nil || msg.EventID == "" || msg.IsPending {
		return false
	}
	var advanced, anchorCleared, clearedUnread bool
	s.store.WithLock(func(st *state.Store) {
		advanced = st.AdvanceReadPositionLocked(roomID, msg)
		if atBottom {
			anchorCleared = st.SetScrollAnchorLocked(roomID, "", 0)
			if r, ok := st.Rooms[roomID]; ok && r.IsUnread() {
				r.SetMarkedUnread(false)
				clearedUnread = true
				st.RebuildSpacesLocked()
			}
		}
		if advanced || anchorCleared {
			s.QueueReadPosition(roomID, st.ReadPositions[roomID], atBottom)
		}
	})
	if atBottom && (advanced || clearedUnread) {
		s.MarkRead(ctx, roomID, msg.EventID)
	}
	if advanced || anchorCleared || clearedUnread {
		s.notify()
		return true
	}
	return false
}

// MarkRoomEnteredRead clears unread badges when entering a room that is
// already caught up without a saved scroll anchor and dispatches a read receipt.
func (s *Service) MarkRoomEnteredRead(ctx context.Context, roomID id.RoomID) {
	if s == nil || s.store == nil || roomID == "" {
		return
	}
	var latestEvtID id.EventID
	var cleared bool
	s.store.WithLock(func(st *state.Store) {
		hasScrollAnchor := st.ReadPositions[roomID].ScrollAnchorID != ""
		unreadAfterRead, _ := st.UnreadCountAfterReadLocked(roomID)
		if unreadAfterRead == 0 && !hasScrollAnchor {
			if r, ok := st.Rooms[roomID]; ok {
				r.SetMarkedUnread(false)
				cleared = true
			}
			if tl := st.Timelines[roomID]; len(tl) > 0 {
				latestEvtID = tl[len(tl)-1].EventID
			}
			st.RebuildSpacesLocked()
		}
	})
	if cleared {
		s.notify()
	}
	if latestEvtID != "" {
		s.MarkRead(ctx, roomID, latestEvtID)
	}
}

func (s *Service) readReceiptType() event.ReceiptType {
	if s.prefs.Get().PrivateReadReceipts {
		return event.ReceiptTypeReadPrivate
	}
	return event.ReceiptTypeRead
}

// MarkRead sends a read receipt for eventID in roomID's main timeline, which
// leaves its threads unread on servers with threaded receipts.
func (s *Service) MarkRead(ctx context.Context, roomID id.RoomID, eventID id.EventID) {
	if s == nil {
		return
	}
	var threadID string
	if s.threadedReceipts() {
		threadID = string(event.ReadReceiptThreadMain)
	}
	s.sendReceipt(ctx, roomID, eventID, threadID)
}

// SaveReadPosition persists a room's last read event and viewport anchor to SQLite.
func (s *Service) SaveReadPosition(ctx context.Context, roomID id.RoomID, pos state.ReadPosition) error {
	if s == nil || s.sqlDB == nil || roomID == "" {
		return nil
	}
	if err := saveReadPositionDB(ctx, s.sqlDB, roomID, pos); err != nil {
		s.log.Warn().Err(err).Stringer("room_id", roomID).Msg("Failed to save room read position")
		return err
	}
	return nil
}

// ClearReadPositions deletes all persisted room read positions (e.g. on logout).
func (s *Service) ClearReadPositions(ctx context.Context) error {
	if s == nil || s.sqlDB == nil {
		return nil
	}
	return clearReadPositionsDB(ctx, s.sqlDB)
}
