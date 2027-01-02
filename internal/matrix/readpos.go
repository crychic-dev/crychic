// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func saveReadPositionDB(ctx context.Context, db *sql.DB, roomID id.RoomID, pos state.ReadPosition) error {
	if db == nil || roomID == "" {
		return nil
	}
	if pos.EventID == "" && pos.ScrollAnchorID == "" {
		_, err := db.ExecContext(ctx, `DELETE FROM crychic_read_positions WHERE room_id = ? AND last_read_event = ''`, roomID)
		return err
	}
	var tsMs int64
	if !pos.Timestamp.IsZero() {
		tsMs = pos.Timestamp.UnixMilli()
	}
	now := time.Now().UnixMilli()
	_, err := db.ExecContext(
		ctx,
		`INSERT INTO crychic_read_positions (room_id, last_read_event, last_read_ts, scroll_anchor_event, scroll_anchor_offset, updated_at)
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
	rows, err := db.QueryContext(ctx, `SELECT room_id, last_read_event, last_read_ts, scroll_anchor_event, scroll_anchor_offset FROM crychic_read_positions`)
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
	_, err := db.ExecContext(ctx, `DELETE FROM crychic_read_positions`)
	return err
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
	s.store.WithTrackedLock(func(st *state.Store) {
		for rid, pos := range positions {
			st.ReadPositions[rid] = pos
			st.MarkRoomDirtyLocked(rid, state.DomainTimeline)
		}
	})
}

const defaultReadPosSaveDebounce = 400 * time.Millisecond

// readSaves holds the read positions waiting to be written.
type readSaves struct {
	mu        sync.Mutex
	pending   map[id.RoomID]state.ReadPosition
	debouncer *debouncer
	// done closes when the last batch taken is written.
	done <-chan struct{}
	// delay replaces defaultReadPosSaveDebounce when set.
	delay time.Duration
}

func (r *readSaves) lock() {
	r.mu.Lock()
	if r.debouncer == nil {
		r.debouncer = newDebouncer(&r.mu)
		r.pending = make(map[id.RoomID]state.ReadPosition)
	}
}

// queue adds pos to the next batch, which write gets after the debounce
// delay, or in the background right away when immediate is set.
func (r *readSaves) queue(roomID id.RoomID, pos state.ReadPosition, immediate bool, write func(map[id.RoomID]state.ReadPosition)) {
	r.lock()
	defer r.mu.Unlock()
	r.pending[roomID] = pos
	if immediate {
		go r.takeLocked(write)()
		return
	}
	delay := r.delay
	if delay <= 0 {
		delay = defaultReadPosSaveDebounce
	}
	r.debouncer.schedule(delay, func() any {
		return r.takeLocked(write)
	}, func(batch any) {
		if fn, ok := batch.(func()); ok {
			fn()
		}
	})
}

// take returns a function that writes the queued positions after every batch
// taken before.
func (r *readSaves) take(write func(map[id.RoomID]state.ReadPosition)) func() {
	r.lock()
	defer r.mu.Unlock()
	return r.takeLocked(write)
}

// Reserve the batch's place before unlocking, even if its writer starts late.
func (r *readSaves) takeLocked(write func(map[id.RoomID]state.ReadPosition)) func() {
	r.debouncer.cancel()
	batch, prev := r.pending, r.done
	r.pending = make(map[id.RoomID]state.ReadPosition)
	var done chan struct{}
	if len(batch) > 0 {
		done = make(chan struct{})
		r.done = done
	}
	return func() {
		if prev != nil {
			<-prev
		}
		if done != nil {
			defer close(done)
			write(batch)
		}
	}
}

// discard drops the queued positions and waits for the batches taken before.
func (r *readSaves) discard() {
	r.lock()
	clear(r.pending)
	wait := r.takeLocked(nil)
	r.mu.Unlock()
	wait()
}

func (r *readSaves) drop(roomID id.RoomID) {
	r.lock()
	defer r.mu.Unlock()
	delete(r.pending, roomID)
}

// QueueReadPosition coalesces SQLite writes, flushing asynchronously when
// immediate is set. Queue under the store lock so a delayed pane cannot
// overwrite newer progress or a newer main-pane anchor.
func (s *Service) QueueReadPosition(roomID id.RoomID, pos state.ReadPosition, immediate bool) {
	if s == nil || s.sqlDB == nil || roomID == "" {
		return
	}
	s.timeline.saves.queue(roomID, pos, immediate, s.writeReadPositionBatch)
}

// FlushReadPositionsAsync persists all queued read positions asynchronously.
func (s *Service) FlushReadPositionsAsync() {
	if s == nil {
		return
	}
	go s.timeline.saves.take(s.writeReadPositionBatch)()
}

// FlushReadPositions synchronously persists all queued read positions to SQLite.
func (s *Service) FlushReadPositions() {
	if s == nil {
		return
	}
	s.timeline.saves.take(s.writeReadPositionBatch)()
}

func (s *Service) writeReadPositionBatch(batch map[id.RoomID]state.ReadPosition) {
	if len(batch) == 0 {
		return
	}
	ctx := context.Background()
	for rid, pos := range batch {
		_ = s.SaveReadPosition(ctx, rid, pos)
	}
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
	s.store.WithTrackedLock(func(st *state.Store) {
		for _, m := range todo {
			if st.AdoptReadMarkerLocked(m.roomID, m.eventID, m.ts) {
				s.QueueReadPosition(m.roomID, st.ReadPositions[m.roomID], false)
			}
		}
	})
}

// SetScrollAnchor updates roomID's viewport scroll anchor in state and queues
// SQLite persistence when it changes.
func (s *Service) SetScrollAnchor(roomID id.RoomID, paneID string, anchorID id.EventID, offset float32, immediate bool) bool {
	if s == nil || s.store == nil || roomID == "" || paneID != mxmodel.MainPaneID {
		return false
	}
	var changed bool
	s.store.WithTrackedLock(func(st *state.Store) {
		changed = st.SetScrollAnchorLocked(roomID, anchorID, offset)
		if changed {
			s.QueueReadPosition(roomID, st.ReadPositions[roomID], immediate)
		}
	})
	return changed
}

// AdvanceReadPosition shares progress across panes. Only the main pane owns
// the persisted viewport; an older viewport cannot mark newer messages read.
// A nil msg at the bottom of an empty live window clears the main timeline's
// unread state locally, since there is no event to send a receipt for.
func (s *Service) AdvanceReadPosition(ctx context.Context, roomID id.RoomID, paneID string, msg *state.Message, atBottom bool) bool {
	if s == nil || s.store == nil || roomID == "" {
		return false
	}
	if msg == nil {
		return atBottom && s.readEmptyMainTimeline(roomID)
	}
	if msg.EventID == "" || msg.IsPending || msg.ThreadRoot != "" {
		return false
	}
	var advanced, anchorCleared, clearedUnread, caughtUp bool
	s.store.WithTrackedLock(func(st *state.Store) {
		advanced = st.AdvanceReadPositionLocked(roomID, msg)
		if atBottom && paneID == mxmodel.MainPaneID {
			anchorCleared = st.SetScrollAnchorLocked(roomID, "", 0)
		}
		pos := st.ReadPositions[roomID]
		caughtUp = atBottom && pos.EventID == msg.EventID
		if live := st.Timelines[roomID]; caughtUp && len(live) > 0 {
			caughtUp = live[len(live)-1].EventID == msg.EventID
		}
		if caughtUp && st.ReadMainTimelineLocked(roomID) {
			clearedUnread = true
			st.RebuildSpacesLocked()
		}
		if advanced || anchorCleared {
			s.QueueReadPosition(roomID, pos, atBottom)
		}
	})
	if caughtUp && (advanced || clearedUnread) {
		s.MarkRead(ctx, roomID, msg.EventID)
	}
	if advanced || anchorCleared || clearedUnread {
		s.notify()
		return true
	}
	return false
}

func (s *Service) readEmptyMainTimeline(roomID id.RoomID) bool {
	var cleared bool
	s.store.WithTrackedLock(func(st *state.Store) {
		if len(st.Timelines[roomID]) == 0 && st.ReadMainTimelineLocked(roomID) {
			cleared = true
			st.RebuildSpacesLocked()
		}
	})
	if cleared {
		s.notify()
	}
	return cleared
}

// MarkRoomEnteredRead clears the main timeline's unread counts when entering a room that is
// already caught up without a saved scroll anchor and dispatches a read receipt.
func (s *Service) MarkRoomEnteredRead(ctx context.Context, roomID id.RoomID, paneID string) {
	if s == nil || s.store == nil || roomID == "" {
		return
	}
	var latestEvtID id.EventID
	var cleared bool
	s.store.WithTrackedLock(func(st *state.Store) {
		hasScrollAnchor := paneID == mxmodel.MainPaneID && st.ReadPositions[roomID].ScrollAnchorID != ""
		unreadAfterRead, _ := st.UnreadCountAfterReadLocked(roomID)
		if unreadAfterRead == 0 && !hasScrollAnchor {
			cleared = st.ReadMainTimelineLocked(roomID)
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
