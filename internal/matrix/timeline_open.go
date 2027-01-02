// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"slices"

	"maunium.net/go/mautrix/id"

	"crychic/internal/hicli/database"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

// OpenTimeline returns a landing, never a receipt. Only the pane that actually
// lands there can decide whether the read position may still be advanced.
func (s *Service) OpenTimeline(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
	rid := req.RoomID
	result := mxmodel.TimelineOpenResult{RoomID: rid}
	if s == nil || s.store == nil || s.client == nil || !s.client.IsLoggedIn() || rid == "" || req.Kind == mxmodel.TimelineEntryEvent && req.TargetEventID == "" {
		result.Err = mxerr.ErrClientUnavailable
		return result
	}
	if req.PaneID == "" {
		req.PaneID = mxmodel.MainPaneID
	}
	generation, end := s.beginFocus(rid, req.PaneID)
	defer end()
	original := mxmodel.NormalizeAnchorEventID(req.TargetEventID)
	current := func(st *state.Store) bool {
		result.Err = ctx.Err()
		if result.Err == nil && !st.FocusCurrentLocked(rid, req.PaneID, generation) {
			result.Err = context.Canceled
		}
		return result.Err == nil
	}
	var done, changed bool
	var target id.EventID
	var offset float32
	resolve := func(st *state.Store) {
		result, done = mxmodel.ResolveLiveTimelineEntryLocked(st, req)
		if !done {
			result, target, offset = mxmodel.TimelineTargetLocked(st, req)
			return
		}
		if result.Err != nil {
			return
		}
		if result.Session == 0 && st.ClearFocusedTimelineLocked(rid, req.PaneID) {
			changed = true
		}
		room := st.TimelineRoomLocked(rid)
		s.timeline.remember(rid, room != nil && room.TimelineHydrated)
	}
	finish := func() mxmodel.TimelineOpenResult {
		if changed {
			s.notify()
		}
		if result.Err == nil && req.Kind == mxmodel.TimelineEntryEvent {
			result.ResolveTarget(result.ResolvedEventID, original, 0)
		}
		return result
	}
	s.store.WithTrackedLock(func(st *state.Store) {
		if current(st) {
			resolve(st)
		}
	})
	if done || result.Err != nil {
		return finish()
	}
	if s.client.DB == nil {
		result.Err = mxerr.ErrClientUnavailable
		return result
	}

	// A room turn covers the local page and its cursors, never a /context wait.
	release, err := s.timeline.acquireTurn(ctx, rid, true)
	if err != nil {
		result.Err = err
		return result
	}
	if req.Kind == mxmodel.TimelineEntryEvent {
		if root := s.threadRootOfEventID(ctx, rid, original); root != "" {
			req.TargetEventID = root
			target = root
		}
	}
	left := s.store.IsLeftRoom(rid)
	var members func(*state.Store)
	if evts, err := s.client.GetRoomState(ctx, rid, true, false, false); err == nil && len(evts) > 0 {
		members = s.prepareRoomState(rid, evts)
	}
	pins, havePins := s.readRoomPins(ctx, rid, req.PaneID)
	page, _, err := s.client.PaginateCachedToEvent(ctx, rid, target, cachedRestoreTailLimit, cachedRestoreExtraBefore, cachedRestoreMaxEvents)
	if err != nil {
		release()
		result.Err = err
		return result
	}
	applyPage := s.prepareRoomPage(ctx, rid, page)
	s.store.WithTrackedLock(func(st *state.Store) {
		if !current(st) {
			return
		}
		if members != nil {
			members(st)
			changed = true
		}
		if havePins {
			pins.apply(st, rid)
			changed = true
		}
		if applyPage != nil {
			applyPage(st)
			changed = true
			s.timeline.remember(rid, true)
		} else if left && len(st.Timelines[rid]) > 0 && st.LeftRooms[rid] != nil {
			st.LeftRooms[rid].TimelineHydrated = true
		}
		resolve(st)
	})
	tryContext := func(local bool) {
		window, err := s.loadFocusWindow(ctx, rid, target, local)
		if err != nil {
			result.Err = err
			return
		}
		if window == nil {
			return
		}
		s.store.WithTrackedLock(func(st *state.Store) {
			if !current(st) {
				return
			}
			done, _ = s.installFocusLocked(st, req, window, &result, target, offset)
			if done && result.Err == nil {
				changed = true
				s.timeline.remember(rid, false)
			}
		})
	}
	if !done && result.Err == nil && target != "" {
		tryContext(true)
	}
	release()
	if done || result.Err != nil {
		return finish()
	}

	if page == nil {
		if left {
			err = s.PaginateOlder(ctx, rid)
		} else {
			page, err = s.paginatePage(ctx, rid, database.TimelinePos{}, cachedRestoreTailLimit)
		}
		if err == nil {
			applyPage = s.prepareRoomPage(ctx, rid, page)
			s.store.WithTrackedLock(func(st *state.Store) {
				if !current(st) {
					return
				}
				if applyPage != nil {
					applyPage(st)
					changed = true
					s.timeline.remember(rid, true)
				}
				resolve(st)
			})
		} else if target == "" {
			result.Err = err
		}
	}
	if !done && result.Err == nil && target != "" {
		tryContext(false)
	}
	if !done && result.Err == nil {
		result.Err = errFocusTargetNotRendered
	}
	return finish()
}

// WarmRoomBackground runs off the viewport path, after the pane has landed.
func (s *Service) WarmRoomBackground(ctx context.Context, roomID id.RoomID) {
	if s == nil || s.store == nil || roomID == "" {
		return
	}
	go s.evictInactiveRoomsAsync()
	if s.client == nil || !s.client.IsLoggedIn() || s.client.DB == nil || s.store.IsLeftRoom(roomID) || ctx.Err() != nil {
		return
	}
	var pins, replies []id.EventID
	s.store.WithRLock(func(st *state.Store) {
		for _, pin := range st.PinnedMessages[roomID] {
			if !pin.Resolved {
				pins = append(pins, pin.EventID)
			}
		}
		collect := func(messages []*state.Message) {
			for _, msg := range messages {
				if msg != nil && msg.ReplyTo != nil && !msg.ReplyTo.Resolved {
					replies = append(replies, msg.ReplyTo.EventID)
				}
			}
		}
		collect(st.Timelines[roomID])
		for _, ft := range st.FocusedTimelines[roomID] {
			collect(ft.Messages)
		}
	})
	s.resolvePendingRepliesAsync(roomID, replies)
	if len(pins) > 0 {
		go s.resolveMissingPinnedEvents(roomID, pins)
	}
	if room, err := s.client.DB.Room.Get(ctx, roomID); err == nil && room != nil && !room.HasMemberList {
		evts, err := s.client.GetRoomState(ctx, roomID, true, true, false)
		if err != nil {
			s.log.Warn().Err(err).Stringer("room_id", roomID).Msg("Failed to fetch room members")
		} else if ctx.Err() == nil && !s.store.IsLeftRoom(roomID) {
			s.ingestRoomState(roomID, evts)
			s.notify()
		}
	}
	if ctx.Err() == nil && slices.Contains(s.roomViews().visibleRooms, roomID) && !s.store.IsLeftRoom(roomID) {
		s.presence.FetchRoom(ctx, roomID)
	}
}
