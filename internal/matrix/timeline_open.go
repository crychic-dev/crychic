// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"slices"

	"maunium.net/go/mautrix/id"

	"crychic/internal/hicli/database"
	"crychic/internal/hicli/jsoncmd"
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
	var done, changed, hydrated, alreadyHydrated bool
	var target id.EventID
	var offset float32
	landLive := func(st *state.Store) {
		if result.Session == 0 && st.ClearFocusedTimelineLocked(rid, req.PaneID) {
			changed = true
		}
		room := st.TimelineRoomLocked(rid)
		s.timeline.remember(rid, hydrated || (room != nil && room.TimelineHydrated))
	}
	resolve := func(st *state.Store) {
		if hydrated {
			result, done = mxmodel.ResolveTimelineEntryLocked(st, req, true)
		} else {
			result, done = mxmodel.ResolveLiveTimelineEntryLocked(st, req)
		}
		if !done {
			result, target, offset = mxmodel.TimelineTargetLocked(st, req)
		} else if result.Err == nil {
			landLive(st)
		}
	}
	failed := func() bool { return !done || result.Err != nil }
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
			if room := st.TimelineRoomLocked(rid); room != nil {
				alreadyHydrated = room.TimelineHydrated
			}
			resolve(st)
		}
	})
	if done || result.Err != nil {
		return finish()
	}
	if s.client.DB == nil {
		result.Err = mxerr.ErrClientUnavailable
		return finish()
	}

	if req.Kind == mxmodel.TimelineEntryEvent {
		if root := s.threadRootOfEventID(ctx, rid, original); root != "" {
			req.TargetEventID = root
			target = root
		}
	}
	left := s.store.IsLeftRoom(rid)
	land := func(page *jsoncmd.PaginationResponse, publish func(*state.Store)) {
		applyPage := s.prepareRoomPage(ctx, rid, page)
		s.store.WithTrackedLock(func(st *state.Store) {
			if !current(st) {
				return
			}
			if publish != nil {
				publish(st)
			}
			if applyPage != nil {
				applyPage(st)
				changed = true
				hydrated = true
				s.timeline.remember(rid, true)
			}
			resolve(st)
		})
	}
	cached := func() (*jsoncmd.PaginationResponse, bool) {
		page, found, err := s.client.PaginateCachedToEvent(ctx, rid, target, cachedRestoreTailLimit, cachedRestoreExtraBefore, cachedRestoreMaxEvents)
		if err != nil {
			result.Err = err
		}
		return page, found
	}
	tryContext := func(local bool) {
		if !done && result.Err == nil && target != "" {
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
	}
	// A room turn covers the local page and its cursors, never a /context wait.
	readLocal := func(read func()) {
		if s.client.DB == nil || done || result.Err != nil {
			return
		}
		release, err := s.timeline.acquireTurn(ctx, rid, true)
		if err != nil {
			result.Err = err
			return
		}
		defer release()
		read()
		tryContext(true)
	}

	var page *jsoncmd.PaginationResponse
	readLocal(func() {
		var members func(*state.Store)
		var pins roomPins
		var havePins bool
		if !alreadyHydrated {
			if evts, err := s.client.GetRoomState(ctx, rid, true, false, false); err == nil && len(evts) > 0 {
				members = s.prepareRoomState(rid, evts)
			}
			pins, havePins = s.readRoomPins(ctx, rid, req.PaneID)
		}
		initial := target
		var found bool
		if page, found = cached(); result.Err != nil {
			return
		}
		if alreadyHydrated && !found {
			return
		}
		land(page, func(st *state.Store) {
			if members != nil {
				members(st)
				changed = true
			}
			if havePins {
				pins.apply(st, rid)
				changed = true
			}
			if lr := st.LeftRooms[rid]; page == nil && lr != nil && len(st.Timelines[rid]) > 0 {
				lr.TimelineHydrated = true
				hydrated = true
			}
		})
		// The unread watermark can only be placed once the window is loaded.
		if initial == "" && !done && result.Err == nil && target != "" {
			if more, found := cached(); found && result.Err == nil {
				land(more, nil)
			}
		}
	})

	if !done && result.Err == nil && page == nil && req.Kind != mxmodel.TimelineEntryEvent {
		var err error
		if left {
			err = s.PaginateOlder(ctx, rid)
		} else {
			page, err = s.paginatePage(ctx, rid, database.TimelinePos{}, cachedRestoreTailLimit)
		}
		if err == nil {
			land(page, func(st *state.Store) {
				if page == nil {
					if r := st.TimelineRoomLocked(rid); r != nil {
						if !left {
							r.HistoryStart = state.HistoryReached
							r.TimelineHydrated = true
							hydrated = true
							changed = true
							st.MarkRoomDirtyLocked(rid, state.DomainTimeline)
						} else if r.HistoryStart == state.HistoryReached {
							r.TimelineHydrated = true
							hydrated = true
						}
					} else {
						hydrated = true
					}
				}
			})
		} else if target == "" {
			result.Err = err
		}
	}
	tryContext(false)

	// A dead saved anchor lands where an entry without one would. current
	// keeps cancellation and a newer request from being masked.
	if req.Kind == mxmodel.TimelineEntryDefault && result.Branch == mxmodel.TimelineLandSavedAnchor && failed() {
		req.UsePaneAnchor, req.SavedAnchorID, req.SavedAnchorOffset = true, "", 0
		s.store.WithTrackedLock(func(st *state.Store) {
			if current(st) {
				resolve(st)
			}
		})
		if !done && result.Err == nil && result.Branch == mxmodel.TimelineLandUnreadDivider && target != "" {
			readLocal(func() {
				if more, found := cached(); found && result.Err == nil {
					land(more, nil)
				}
			})
			tryContext(false)
		}
	}
	// Only an explicit jump reports a missing target; an unfetchable unread
	// divider lands at the live bottom.
	if req.Kind != mxmodel.TimelineEntryEvent && result.Branch == mxmodel.TimelineLandUnreadDivider && failed() {
		s.store.WithTrackedLock(func(st *state.Store) {
			if !current(st) {
				return
			}
			result.Branch, result.Session, result.ResolvedEventID, result.ExactMatch, result.AnchorOffset = mxmodel.TimelineLandBottom, 0, "", false, 0
			done = true
			landLive(st)
		})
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
