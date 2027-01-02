// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"

	"crychic/internal/hicli/database"
	"crychic/internal/hicli/jsoncmd"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/matrix/mxmodel"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

type focusedPaginateKey struct {
	roomID  id.RoomID
	paneID  string
	session uint64
	forward bool
}

const (
	focusedContextLimit  = 50
	focusedPaginateLimit = 50
)

func cloneMessage(m *state.Message) *state.Message {
	if m == nil {
		return nil
	}
	cp := *m
	if len(m.Reactions) > 0 {
		cp.Reactions = append([]state.Reaction(nil), m.Reactions...)
	}
	if len(m.Receipts) > 0 {
		cp.Receipts = append([]state.Receipt(nil), m.Receipts...)
	}
	if m.ReplyTo != nil {
		ref := *m.ReplyTo
		cp.ReplyTo = &ref
	}
	return &cp
}

// spliceLiveOverlapLocked bridges focusedMsgs onto live when any event after
// minIdx already exists in live, returning the bridged slice and true if
// live was reached. Live messages are cloned so live and focused slices never
// share *state.Message pointers.
func spliceLiveOverlapLocked(focusedMsgs, live []*state.Message, minIdx int) ([]*state.Message, bool) {
	if len(live) == 0 || minIdx < 0 || minIdx >= len(focusedMsgs) {
		return focusedMsgs, false
	}
	liveIndex := make(map[id.EventID]int, len(live))
	for i, m := range live {
		if m != nil && m.EventID != "" {
			liveIndex[m.EventID] = i
		}
	}
	overlapFocused := -1
	overlapLive := -1
	for i := minIdx; i < len(focusedMsgs); i++ {
		m := focusedMsgs[i]
		if m == nil || m.EventID == "" {
			continue
		}
		if li, ok := liveIndex[m.EventID]; ok {
			overlapFocused = i
			overlapLive = li
			break
		}
	}
	if overlapFocused < 0 {
		return focusedMsgs, false
	}
	seen := make(map[id.EventID]struct{}, overlapFocused+len(live)-overlapLive)
	out := make([]*state.Message, 0, overlapFocused+len(live)-overlapLive)
	for _, m := range focusedMsgs[:overlapFocused] {
		if m == nil {
			continue
		}
		if m.EventID != "" {
			seen[m.EventID] = struct{}{}
		}
		out = append(out, m)
	}
	for _, m := range live[overlapLive:] {
		if m == nil {
			continue
		}
		if m.EventID != "" {
			if _, dup := seen[m.EventID]; dup {
				continue
			}
			seen[m.EventID] = struct{}{}
		}
		out = append(out, cloneMessage(m))
	}
	return out, true
}

func (s *Service) beginFocus(roomID id.RoomID, paneID string) (uint64, func()) {
	var generation uint64
	s.store.WithTrackedLock(func(st *state.Store) { generation = st.BeginFocusLocked(roomID, paneID) })
	return generation, func() {
		s.store.WithTrackedLock(func(st *state.Store) { st.EndFocusLocked(roomID, paneID, generation) })
	}
}

// FocusMessage loads an event and its surrounding context via /context and
// installs a detached FocusedTimeline for roomID when the event is not already
// in the room's live timeline.
func (s *Service) FocusMessage(ctx context.Context, roomID id.RoomID, paneID string, targetEventID id.EventID) (id.EventID, error) {
	if s == nil || s.client == nil || !s.client.IsLoggedIn() || roomID == "" || targetEventID == "" {
		return "", mxerr.ErrClientUnavailable
	}
	generation, end := s.beginFocus(roomID, paneID)
	defer end()
	if root := s.threadRootOfEventID(ctx, roomID, targetEventID); root != "" {
		targetEventID = root
	}
	return s.focusEvent(ctx, roomID, paneID, generation, targetEventID, false)
}

// FocusReadMarker is FocusMessage for a read marker, which may point at an
// event Crychic does not render; that resolves to the nearest rendered message.
func (s *Service) FocusReadMarker(ctx context.Context, roomID id.RoomID, paneID string, markerID id.EventID) (id.EventID, bool) {
	if s == nil || s.client == nil || !s.client.IsLoggedIn() || roomID == "" || markerID == "" {
		return "", false
	}
	generation, end := s.beginFocus(roomID, paneID)
	defer end()
	resolved, err := s.focusEvent(ctx, roomID, paneID, generation, markerID, true)
	return resolved, err == nil
}

// errFocusTargetNotRendered reports a /context target that produces no
// rendered message when the caller did not ask for the nearest one.
var errFocusTargetNotRendered = mxmodel.ErrTimelineTargetNotRendered

func (s *Service) eventTimelinePos(ctx context.Context, roomID id.RoomID, ev *database.Event) (database.TimelinePos, bool) {
	if ev == nil {
		return database.TimelinePos{}, false
	}
	if !ev.TimelinePos.IsZero() {
		return ev.TimelinePos, true
	}
	if ev.RowID == 0 || s.client == nil || s.client.DB == nil {
		return database.TimelinePos{}, false
	}
	_, pos, found, err := s.client.DB.Timeline.GetItemPosition(ctx, roomID, ev.RowID)
	if err != nil || !found {
		return database.TimelinePos{}, false
	}
	return pos, true
}

func (s *Service) convertFocusedContext(targetEventID id.EventID, resp *jsoncmd.EventContextResponse) (msgs []*state.Message, resolvedTarget id.EventID, targetPos int) {
	s.timeline.putEvents(resp.RelatedEvents, resp.Before, []*database.Event{resp.Event}, resp.After)

	resolvedTarget = targetEventID
	if resp.Event.RelationType == event.RelReplace && resp.Event.RelatesTo != "" {
		resolvedTarget = resp.Event.RelatesTo
	}

	seen := make(map[id.EventID]struct{}, 1+len(resp.Before)+len(resp.After))
	msgs = make([]*state.Message, 0, 1+len(resp.Before)+len(resp.After))
	appendConverted := func(ev *database.Event) {
		if ev == nil {
			return
		}
		msg := s.convertEvent(ev)
		if msg == nil || msg.ThreadRoot != "" {
			return
		}
		if msg.EventID != "" {
			if _, dup := seen[msg.EventID]; dup {
				return
			}
			seen[msg.EventID] = struct{}{}
		}
		msgs = append(msgs, msg)
	}
	// Before is reverse chronological and After is chronological.
	for i := len(resp.Before) - 1; i >= 0; i-- {
		appendConverted(resp.Before[i])
	}
	targetPos = len(msgs)
	appendConverted(resp.Event)
	for _, ev := range resp.After {
		appendConverted(ev)
	}
	return msgs, resolvedTarget, targetPos
}

// focusEvent is FocusMessage's implementation. With nearest set, a target
// Crychic does not render (state, redacted, hidden) resolves to the first
// rendered message after it, else the last one before it.
func (s *Service) focusEvent(ctx context.Context, roomID id.RoomID, paneID string, generation uint64, targetEventID id.EventID, nearest bool) (id.EventID, error) {
	hidden := func(st *state.Store, msg *state.Message) bool {
		return !nearest && st.HideDeletedMessages && msg.IsRedacted && st.Threads[roomID][msg.EventID].Count == 0
	}
	var err error
	inLive := false
	current := func(st *state.Store) bool {
		if err = ctx.Err(); err == nil && !st.FocusCurrentLocked(roomID, paneID, generation) {
			err = context.Canceled
		}
		return err == nil
	}
	focusLive := func(st *state.Store) {
		if !current(st) {
			return
		}
		idx := st.MessageIndexLocked(roomID, targetEventID)
		if idx < 0 {
			return
		}
		inLive = true
		if hidden(st, st.Timelines[roomID][idx]) {
			err = mxerr.ErrHiddenDeletedMessage
			return
		}
		st.ClearFocusedTimelineLocked(roomID, paneID)
	}
	s.store.WithTrackedLock(focusLive)
	if err == nil && !inLive && s.client.DB != nil {
		// Hydrate nearby cached targets within the live segment before falling
		// back to local chunks or /context.
		if page, found, pageErr := s.client.PaginateCachedToEvent(ctx, roomID, targetEventID, cachedRestoreTailLimit, cachedRestoreExtraBefore, cachedRestoreMaxEvents); pageErr == nil && found && page != nil {
			s.ingestRoomPage(roomID, page, current)
			s.store.WithTrackedLock(focusLive)
		}
	}
	if err != nil {
		return "", err
	}
	if inLive {
		s.notify()
		return targetEventID, nil
	}

	req := mxmodel.TimelineOpenRequest{RoomID: roomID, PaneID: paneID}
	if !nearest {
		req.Kind = mxmodel.TimelineEntryEvent
	}
	var result mxmodel.TimelineOpenResult
	var missingReplies []id.EventID
	for _, local := range []bool{true, false} {
		window, loadErr := s.loadFocusWindow(ctx, roomID, targetEventID, local)
		if loadErr != nil {
			return "", loadErr
		}
		if window == nil {
			continue
		}
		var done bool
		s.store.WithTrackedLock(func(st *state.Store) {
			if !current(st) {
				return
			}
			req.Filter.HideDeleted = !nearest && st.HideDeletedMessages
			done, missingReplies = s.installFocusLocked(st, req, window, &result, targetEventID, 0)
		})
		if err != nil {
			return "", err
		}
		if done {
			if result.Err == nil {
				s.notify()
				s.resolvePendingRepliesAsync(roomID, missingReplies)
			}
			return result.ResolvedEventID, result.Err
		}
	}
	return "", errFocusTargetNotRendered
}

type focusWindow struct {
	timeline  state.FocusedTimeline
	insertion int
	summaries pageThreadSummaries
	receipts  map[id.EventID][]*database.Receipt
	canExpand bool
}

func (s *Service) loadFocusWindow(ctx context.Context, roomID id.RoomID, target id.EventID, local bool) (*focusWindow, error) {
	var resp *jsoncmd.EventContextResponse
	var older, newer bool
	if local {
		if s.client.DB == nil {
			return nil, nil
		}
		var found bool
		var err error
		resp, older, newer, found, err = s.client.GetLocalEventContext(ctx, roomID, target, focusedContextLimit)
		if err != nil {
			s.log.Debug().Err(err).Stringer("room_id", roomID).Msg("GetLocalEventContext failed")
		}
		if !found || err != nil {
			return nil, ctx.Err()
		}
	} else {
		var err error
		resp, err = s.client.GetEventContext(ctx, roomID, target, focusedContextLimit)
		if err != nil {
			return nil, err
		}
	}
	if resp == nil || resp.Event == nil {
		return nil, errFocusTargetNotRendered
	}
	msgs, resolved, insertion := s.convertFocusedContext(target, resp)
	if local && resolved != target && state.MessageIndexInSlice(msgs, resolved) < 0 {
		// An edit may reference a message outside this chunk.
		if orig, before, after, found, err := s.client.GetLocalEventContext(ctx, roomID, resolved, focusedContextLimit); err == nil && found && orig != nil && orig.Event != nil {
			resp, older, newer = orig, before, after
			msgs, resolved, insertion = s.convertFocusedContext(resolved, resp)
		}
	}
	window := &focusWindow{insertion: insertion, canExpand: local && (older || newer || resolved != target)}
	ft := &window.timeline
	ft.Messages, ft.TargetEventID = msgs, resolved
	ft.HistoryStart, ft.HistoryEnd = state.HistoryReached, state.HistoryReached
	var olderCursor, newerCursor database.TimelinePos
	if local {
		olderCursor = nextPaginationCursor(resp.Event.TimelinePos, resp.Before)
		newerCursor = nextForwardPaginationCursor(resp.Event.TimelinePos, resp.After)
		ids := make([]id.EventID, 0, len(msgs))
		for i := len(msgs) - 1; i >= 0; i-- {
			ids = append(ids, msgs[i].EventID)
		}
		if len(ids) > 0 {
			receipts, err := s.client.GetReceipts(ctx, roomID, ids)
			if err != nil {
				s.log.Debug().Err(err).Stringer("room_id", roomID).Msg("Failed to load context receipts")
			}
			window.receipts = receipts
		}
	} else {
		ft.StartToken, ft.EndToken = resp.Start, resp.End
		oldest, newest := resp.Event, resp.Event
		if len(resp.Before) > 0 {
			oldest = resp.Before[len(resp.Before)-1]
		}
		if len(resp.After) > 0 {
			newest = resp.After[len(resp.After)-1]
		}
		if pos, ok := s.eventTimelinePos(ctx, roomID, oldest); ok {
			olderCursor = pos
			ft.StartToken = ""
		}
		if pos, ok := s.eventTimelinePos(ctx, roomID, newest); ok {
			newerCursor = pos
			ft.EndToken = ""
		}
		older = ft.StartToken != "" || !olderCursor.IsZero()
		newer = ft.EndToken != "" || !newerCursor.IsZero()
	}
	ft.OlderCursor = state.TimelinePos{Rank: olderCursor.Rank, Seq: olderCursor.Seq}
	ft.NewerCursor = state.TimelinePos{Rank: newerCursor.Rank, Seq: newerCursor.Seq}
	if older {
		ft.HistoryStart = state.HistoryMore
	}
	if newer {
		ft.HistoryEnd = state.HistoryMore
	}
	window.summaries = s.prepareThreadSummaries(ctx, roomID, resp.Before, []*database.Event{resp.Event}, resp.After)
	return window, ctx.Err()
}

func (s *Service) installFocusLocked(st *state.Store, req mxmodel.TimelineOpenRequest, window *focusWindow, result *mxmodel.TimelineOpenResult, target id.EventID, offset float32) (bool, []id.EventID) {
	roomID := req.RoomID
	ft := &window.timeline
	window.summaries.applyLocked(st, roomID)
	idx, err := mxmodel.TimelineTargetIndexLocked(st, req, ft.Messages, ft.TargetEventID, window.insertion)
	if err != nil {
		result.Err = err
		return true, nil
	}
	if idx < 0 {
		if window.canExpand {
			return false, nil
		}
		result.Err = errFocusTargetNotRendered
		return true, nil
	}
	ft.TargetEventID = ft.Messages[idx].EventID
	result.ResolveTarget(ft.TargetEventID, target, offset)
	s.applyReceiptsLocked(st, roomID, window.receipts)
	if st.MessageIndexLocked(roomID, ft.TargetEventID) >= 0 {
		st.ClearFocusedTimelineLocked(roomID, req.PaneID)
		return true, nil
	}
	var hitLive bool
	ft.Messages, hitLive = spliceLiveOverlapLocked(ft.Messages, st.Timelines[roomID], idx+1)
	if hitLive {
		ft.EndToken = ""
		ft.NewerCursor = state.TimelinePos{}
		ft.HistoryEnd = state.HistoryReached
	}
	result.Session = st.SetFocusedTimelineLocked(roomID, req.PaneID, ft)
	return true, s.resolveSliceRepliesLocked(ft.Messages, nil)
}

// Read the cursor only after the room turn starts; an earlier request may
// have rebalanced chunk ranks while this pane was waiting.
func (s *Service) acquireFocusedTurn(ctx context.Context, roomID id.RoomID, paneID string, forward bool) (uint64, func(), error) {
	key := focusedPaginateKey{roomID: roomID, paneID: paneID, forward: forward}
	s.store.WithRLock(func(st *state.Store) {
		if ft := st.FocusedTimelines[roomID][paneID]; ft != nil {
			key.session = ft.Session
		}
	})
	if key.session == 0 || !s.timeline.claimFocused(key) {
		return 0, nil, nil
	}
	release, err := s.timeline.acquireTurn(ctx, roomID, true)
	if err != nil {
		s.timeline.releaseFocused(key)
		return 0, nil, err
	}
	return key.session, func() { release(); s.timeline.releaseFocused(key) }, nil
}

// PaginateFocusedOlder extends roomID's active FocusedTimeline backward using
// manual /messages pagination until at least one older rendered message is
// prepended or history start is reached.
func (s *Service) PaginateFocusedOlder(ctx context.Context, roomID id.RoomID, paneID string) error {
	if s == nil || s.client == nil || !s.client.IsLoggedIn() || roomID == "" {
		return nil
	}
	session, release, err := s.acquireFocusedTurn(ctx, roomID, paneID, false)
	if release == nil {
		return err
	}
	defer release()
	var token string
	var cursor database.TimelinePos
	var reached bool
	s.store.WithTrackedLock(func(st *state.Store) {
		ft := st.FocusedTimelines[roomID][paneID]
		if ft == nil || ft.Session != session {
			reached = true
			return
		}
		token = ft.StartToken
		cursor = database.TimelinePos{Rank: ft.OlderCursor.Rank, Seq: ft.OlderCursor.Seq}
		if ft.HistoryStart == state.HistoryReached || (cursor.IsZero() && token == "") {
			reached = true
			return
		}
		ft.LoadingOlder = true
		st.MarkRoomDirtyLocked(roomID, state.DomainTimeline)
	})
	if reached {
		return nil
	}
	s.notify()
	defer func() {
		s.store.WithTrackedLock(func(st *state.Store) {
			if ft := st.FocusedTimelines[roomID][paneID]; ft != nil && ft.Session == session {
				ft.LoadingOlder = false
				st.MarkRoomDirtyLocked(roomID, state.DomainTimeline)
			}
		})
		s.notify()
	}()

	for {
		var pageEvents []*database.Event
		var relatedEvents []*database.Event
		var nextToken string
		var nextCursor database.TimelinePos
		var reachedStart bool

		if !cursor.IsZero() {
			resp, err := s.client.Paginate(ctx, roomID, cursor, focusedPaginateLimit, false)
			if err != nil {
				s.log.Debug().Err(err).Stringer("room_id", roomID).Msg("PaginateFocusedOlder chunk page failed")
				return err
			}
			if len(resp.RebalancedRanks) > 0 {
				cursor = database.RemapTimelinePos(cursor, resp.RebalancedRanks)
			}
			pageEvents = resp.Events
			relatedEvents = resp.RelatedEvents
			nextCursor = nextPaginationCursor(cursor, pageEvents)
			reachedStart = !resp.HasMore
		} else {
			resp, err := s.client.PaginateManual(ctx, roomID, "", token, mautrix.DirectionBackward, focusedPaginateLimit)
			if err != nil {
				s.log.Debug().Err(err).Stringer("room_id", roomID).Msg("PaginateFocusedOlder failed")
				return err
			}
			pageEvents = resp.Events
			relatedEvents = resp.RelatedEvents
			nextToken = resp.NextBatch
			if len(pageEvents) > 0 {
				if pos, ok := s.eventTimelinePos(ctx, roomID, pageEvents[len(pageEvents)-1]); ok {
					nextCursor = pos
					nextToken = ""
				}
			}
			if nextCursor.IsZero() && (nextToken == "" || nextToken == token || len(pageEvents) == 0) {
				reachedStart = true
			}
		}

		s.timeline.putEvents(relatedEvents, pageEvents)
		s.refreshThreadSummariesFor(ctx, roomID, pageEvents)

		// DirectionBackward returns newest first; reverse into chronological order.
		converted := make([]*state.Message, 0, len(pageEvents))
		for i := len(pageEvents) - 1; i >= 0; i-- {
			if msg := s.convertEvent(pageEvents[i]); msg != nil && msg.ThreadRoot == "" {
				converted = append(converted, msg)
			}
		}

		var added int
		var done bool
		var missingReplies []id.EventID
		s.store.WithTrackedLock(func(st *state.Store) {
			ft := st.FocusedTimelines[roomID][paneID]
			if ft == nil || ft.Session != session {
				done = true
				return
			}
			existing := make(map[id.EventID]struct{}, len(ft.Messages))
			for _, m := range ft.Messages {
				if m != nil && m.EventID != "" {
					existing[m.EventID] = struct{}{}
				}
			}
			prefix := make([]*state.Message, 0, len(converted))
			for _, m := range converted {
				if m.EventID != "" {
					if _, dup := existing[m.EventID]; dup {
						continue
					}
					existing[m.EventID] = struct{}{}
				}
				prefix = append(prefix, m)
			}
			added = len(prefix)
			if added > 0 {
				ft.Messages = append(prefix, ft.Messages...)
			}
			if reachedStart {
				ft.StartToken = ""
				ft.OlderCursor = state.TimelinePos{}
				ft.HistoryStart = state.HistoryReached
				done = true
			} else if !nextCursor.IsZero() {
				ft.StartToken = ""
				ft.OlderCursor = state.TimelinePos{Rank: nextCursor.Rank, Seq: nextCursor.Seq}
				ft.HistoryStart = state.HistoryMore
			} else {
				ft.StartToken = nextToken
				ft.HistoryStart = state.HistoryMore
			}
			if added > 0 || done {
				ft.Rev++
				st.MarkRoomDirtyLocked(roomID, state.DomainTimeline)
			}
			missingReplies = s.resolveSliceRepliesLocked(ft.Messages, nil)
		})
		s.resolvePendingRepliesAsync(roomID, missingReplies)
		if added > 0 || done {
			return nil
		}
		cursor = nextCursor
		token = nextToken
	}
}

// PaginateFocusedNewer extends roomID's active FocusedTimeline forward using
// manual /messages pagination until at least one newer rendered message is
// appended, the live timeline is reached, or the server reports no newer events.
func (s *Service) PaginateFocusedNewer(ctx context.Context, roomID id.RoomID, paneID string) error {
	if s == nil || s.client == nil || !s.client.IsLoggedIn() || roomID == "" {
		return nil
	}
	session, release, err := s.acquireFocusedTurn(ctx, roomID, paneID, true)
	if release == nil {
		return err
	}
	defer release()
	var token string
	var cursor database.TimelinePos
	var reached bool
	s.store.WithTrackedLock(func(st *state.Store) {
		ft := st.FocusedTimelines[roomID][paneID]
		if ft == nil || ft.Session != session {
			reached = true
			return
		}
		token = ft.EndToken
		cursor = database.TimelinePos{Rank: ft.NewerCursor.Rank, Seq: ft.NewerCursor.Seq}
		if ft.HistoryEnd == state.HistoryReached || (cursor.IsZero() && token == "") {
			reached = true
			return
		}
		ft.LoadingNewer = true
		st.MarkRoomDirtyLocked(roomID, state.DomainTimeline)
	})
	if reached {
		return nil
	}
	s.notify()
	defer func() {
		s.store.WithTrackedLock(func(st *state.Store) {
			if ft := st.FocusedTimelines[roomID][paneID]; ft != nil && ft.Session == session {
				ft.LoadingNewer = false
				st.MarkRoomDirtyLocked(roomID, state.DomainTimeline)
			}
		})
		s.notify()
	}()

	for {
		var pageEvents []*database.Event
		var relatedEvents []*database.Event
		var nextToken string
		var nextCursor database.TimelinePos
		var reachedEnd bool

		if !cursor.IsZero() {
			resp, err := s.client.PaginateForward(ctx, roomID, cursor, focusedPaginateLimit)
			if err != nil {
				s.log.Debug().Err(err).Stringer("room_id", roomID).Msg("PaginateFocusedNewer chunk page failed")
				return err
			}
			if len(resp.RebalancedRanks) > 0 {
				cursor = database.RemapTimelinePos(cursor, resp.RebalancedRanks)
			}
			pageEvents = resp.Events
			relatedEvents = resp.RelatedEvents
			nextCursor = nextForwardPaginationCursor(cursor, pageEvents)
			reachedEnd = !resp.HasMore
		} else {
			resp, err := s.client.PaginateManual(ctx, roomID, "", token, mautrix.DirectionForward, focusedPaginateLimit)
			if err != nil {
				s.log.Debug().Err(err).Stringer("room_id", roomID).Msg("PaginateFocusedNewer failed")
				return err
			}
			pageEvents = resp.Events
			relatedEvents = resp.RelatedEvents
			nextToken = resp.NextBatch
			if len(pageEvents) > 0 {
				if pos, ok := s.eventTimelinePos(ctx, roomID, pageEvents[len(pageEvents)-1]); ok {
					nextCursor = pos
					nextToken = ""
				}
			}
			if nextCursor.IsZero() && (nextToken == "" || nextToken == token || len(pageEvents) == 0) {
				reachedEnd = true
			}
		}

		s.timeline.putEvents(relatedEvents, pageEvents)
		s.refreshThreadSummariesFor(ctx, roomID, pageEvents)

		// DirectionForward returns events in chronological order.
		converted := make([]*state.Message, 0, len(pageEvents))
		for _, ev := range pageEvents {
			if msg := s.convertEvent(ev); msg != nil && msg.ThreadRoot == "" {
				converted = append(converted, msg)
			}
		}

		var added int
		var done bool
		var missingReplies []id.EventID
		s.store.WithTrackedLock(func(st *state.Store) {
			ft := st.FocusedTimelines[roomID][paneID]
			if ft == nil || ft.Session != session {
				done = true
				return
			}
			existing := make(map[id.EventID]struct{}, len(ft.Messages))
			for _, m := range ft.Messages {
				if m != nil && m.EventID != "" {
					existing[m.EventID] = struct{}{}
				}
			}
			prevLen := len(ft.Messages)
			for _, m := range converted {
				if m.EventID != "" {
					if _, dup := existing[m.EventID]; dup {
						continue
					}
					existing[m.EventID] = struct{}{}
				}
				ft.Messages = append(ft.Messages, m)
			}
			var hitLive bool
			ft.Messages, hitLive = spliceLiveOverlapLocked(ft.Messages, st.Timelines[roomID], prevLen)
			added = len(ft.Messages) - prevLen

			if hitLive || reachedEnd {
				ft.EndToken = ""
				ft.NewerCursor = state.TimelinePos{}
				ft.HistoryEnd = state.HistoryReached
				done = true
			} else if !nextCursor.IsZero() {
				ft.EndToken = ""
				ft.NewerCursor = state.TimelinePos{Rank: nextCursor.Rank, Seq: nextCursor.Seq}
				ft.HistoryEnd = state.HistoryMore
			} else {
				ft.EndToken = nextToken
				ft.HistoryEnd = state.HistoryMore
			}
			if added > 0 || done {
				ft.Rev++
				st.MarkRoomDirtyLocked(roomID, state.DomainTimeline)
			}
			missingReplies = s.resolveSliceRepliesLocked(ft.Messages, nil)
		})
		s.resolvePendingRepliesAsync(roomID, missingReplies)
		if added > 0 || done {
			return nil
		}
		cursor = nextCursor
		token = nextToken
	}
}

// ClearFocusedTimeline removes this pane’s focused context without
// emitting a separate state-change notification.
func (s *Service) ClearFocusedTimeline(roomID id.RoomID, paneID string) bool {
	if s == nil || s.store == nil || roomID == "" {
		return false
	}
	var cleared bool
	s.store.WithTrackedLock(func(st *state.Store) {
		cleared = st.ClearFocusedTimelineLocked(roomID, paneID)
	})
	return cleared
}

// PromoteFocusedToLive atomically clears roomID's focused timeline once it has
// reached the live history end and topID is present in the live timeline.
func (s *Service) PromoteFocusedToLive(roomID id.RoomID, paneID string, topID id.EventID) (switched, caughtUp bool) {
	if s == nil || s.store == nil || roomID == "" || topID == "" {
		return false, false
	}
	s.store.WithTrackedLock(func(st *state.Store) {
		ft := st.FocusedTimelines[roomID][paneID]
		if ft == nil || ft.HistoryEnd != state.HistoryReached {
			return
		}
		live := st.Timelines[roomID]
		if len(live) == 0 || state.MessageIndexInSlice(live, topID) < 0 {
			return
		}
		latest := live[len(live)-1]
		if len(ft.Messages) > 0 && ft.Messages[len(ft.Messages)-1] != nil && latest != nil {
			caughtUp = ft.Messages[len(ft.Messages)-1].EventID == latest.EventID
		}
		st.ClearFocusedTimelineLocked(roomID, paneID)
		switched = true
	})
	return switched, caughtUp
}
