// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"strings"
	"time"

	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

const UnreadAutoFollowMax = 8

func NormalizeAnchorEventID(evID id.EventID) id.EventID {
	return id.EventID(strings.TrimPrefix(strings.TrimPrefix(string(evID), "status-group:"), "status:"))
}

type TimelineEntryKind uint8

const (
	TimelineEntryDefault TimelineEntryKind = iota
	TimelineEntryUnread
	TimelineEntryEvent
)

type TimelineLandingBranch uint8

const (
	TimelineLandBottom TimelineLandingBranch = iota
	TimelineLandUnreadAutoFollow
	TimelineLandUnreadDivider
	TimelineLandSavedAnchor
	TimelineLandEvent
)

type TimelineFilter struct {
	HideIgnored    bool
	HideJoinLeaves bool
	HideDeleted    bool
}

func TimelineMessageRenderable(msg *state.Message, filter TimelineFilter, threadReplies int) bool {
	return msg != nil && !(filter.HideIgnored && msg.IsIgnored ||
		filter.HideJoinLeaves && msg.StatusKind.IsJoinLeave() ||
		filter.HideDeleted && msg.IsRedacted && threadReplies == 0)
}

var (
	ErrHiddenDeletedMessage      = errors.New("deleted message is hidden")
	ErrTimelineTargetNotRendered = errors.New("focus target is not rendered")
)

type IgnoredTimelineSender id.UserID

func (IgnoredTimelineSender) Error() string { return "message sender is ignored" }

type TimelineUnreadDivider struct {
	AfterID id.EventID
	AfterTS time.Time
}

type TimelineOpenRequest struct {
	RoomID            id.RoomID
	PaneID            string
	Kind              TimelineEntryKind
	TargetEventID     id.EventID
	SavedAnchorID     id.EventID
	SavedAnchorOffset float32
	UsePaneAnchor     bool
	FocusedPane       bool
	Filter            TimelineFilter
}

type TimelineOpenResult struct {
	RoomID            id.RoomID
	Session           uint64
	Branch            TimelineLandingBranch
	ResolvedEventID   id.EventID
	ExactMatch        bool
	AnchorOffset      float32
	UnreadDivider     TimelineUnreadDivider
	MarkReadOnLand    bool
	MarkReadEventID   id.EventID
	MarkReadTimestamp time.Time
	Err               error
}

// TimelineTargetLocked chooses what to look up, even before the live window
// is hydrated. Recompute after loading: the effective watermark can move.
func TimelineTargetLocked(st *state.Store, req TimelineOpenRequest) (TimelineOpenResult, id.EventID, float32) {
	rid := req.RoomID
	result := TimelineOpenResult{RoomID: rid}
	pos, hasPos := st.ReadPositions[rid]
	if req.UsePaneAnchor || req.PaneID != MainPaneID {
		pos.ScrollAnchorID, pos.ScrollAnchorOffset = "", 0
		if req.UsePaneAnchor {
			pos.ScrollAnchorID, pos.ScrollAnchorOffset = req.SavedAnchorID, req.SavedAnchorOffset
		}
		hasPos = pos.EventID != "" || pos.ScrollAnchorID != ""
	}
	unread, last := st.UnreadCountAfterReadLocked(rid)
	live := st.Timelines[rid]
	room := st.TimelineRoomLocked(rid)
	if len(live) == 0 && room != nil {
		unread = room.UnreadMainMessages
	}
	if unread > 0 {
		result.UnreadDivider = TimelineUnreadDivider{AfterID: pos.EventID, AfterTS: pos.Timestamp}
		if live != nil && last >= 0 && last < len(live) {
			if msg := live[last]; msg != nil {
				result.UnreadDivider = TimelineUnreadDivider{AfterID: msg.EventID, AfterTS: msg.Timestamp}
			}
		}
	}
	switch {
	case req.Kind == TimelineEntryEvent:
		result.Branch = TimelineLandEvent
		return result, NormalizeAnchorEventID(req.TargetEventID), 0
	case req.Kind == TimelineEntryDefault && pos.ScrollAnchorID != "":
		result.Branch = TimelineLandSavedAnchor
		return result, NormalizeAnchorEventID(pos.ScrollAnchorID), pos.ScrollAnchorOffset
	case unread > 0 && (unread >= UnreadAutoFollowMax || !req.FocusedPane || req.Kind == TimelineEntryUnread):
		result.Branch = TimelineLandUnreadDivider
		return result, NormalizeAnchorEventID(result.UnreadDivider.AfterID), 0
	case unread > 0:
		result.Branch = TimelineLandUnreadAutoFollow
	default:
		result.Branch = TimelineLandBottom
	}
	if req.FocusedPane && st.LeftRooms[rid] == nil && (unread > 0 || !hasPos || room != nil && (room.UnreadMainMessages > 0 || room.MarkedUnread)) {
		// An empty window has no event to receipt, but landing still clears it.
		result.MarkReadOnLand = len(live) == 0 && room != nil && (room.UnreadMainMessages > 0 || room.MarkedUnread)
		if live != nil {
			for i := len(live) - 1; i >= 0; i-- {
				msg := live[i]
				if msg != nil && msg.EventID != "" && !msg.IsPending && msg.ThreadRoot == "" && !strings.HasPrefix(string(msg.EventID), "~") {
					result.MarkReadOnLand = true
					result.MarkReadEventID, result.MarkReadTimestamp = msg.EventID, msg.Timestamp
					break
				}
			}
		}
	}
	return result, "", 0
}

// TimelineTargetIndexLocked searches forward from an unrendered marker,
// then backward. An explicit jump must never silently move to a neighbour.
func TimelineTargetIndexLocked(st *state.Store, req TimelineOpenRequest, msgs []*state.Message, target id.EventID, insertion int) (int, error) {
	visible := func(m *state.Message) bool {
		return m != nil && TimelineMessageRenderable(m, req.Filter, st.Threads[req.RoomID][m.EventID].Count)
	}
	idx := state.MessageIndexInSlice(msgs, target)
	if idx >= 0 {
		msg := msgs[idx]
		if visible(msg) {
			return idx, nil
		}
		if req.Kind == TimelineEntryEvent {
			if msg.IsIgnored && req.Filter.HideIgnored {
				return -1, IgnoredTimelineSender(msg.Sender)
			}
			if msg.IsRedacted && req.Filter.HideDeleted && st.Threads[req.RoomID][msg.EventID].Count == 0 {
				return -1, ErrHiddenDeletedMessage
			}
			return -1, ErrTimelineTargetNotRendered
		}
		insertion = idx
	}
	if insertion >= 0 && req.Kind != TimelineEntryEvent {
		for i := insertion; i < len(msgs); i++ {
			if visible(msgs[i]) && msgs[i].EventID != "" {
				return i, nil
			}
		}
		for i := min(insertion, len(msgs)) - 1; i >= 0; i-- {
			if visible(msgs[i]) && msgs[i].EventID != "" {
				return i, nil
			}
		}
	}
	return -1, nil
}

func (result *TimelineOpenResult) ResolveTarget(resolved, target id.EventID, offset float32) {
	result.ResolvedEventID = resolved
	result.ExactMatch = resolved != "" && resolved == target
	result.AnchorOffset = 0
	if result.ExactMatch && result.Branch == TimelineLandSavedAnchor {
		result.AnchorOffset = offset
	}
}

// ResolveLiveTimelineEntryLocked is read-only. A false result needs more
// history; a hidden explicit target is a definitive result with an error.
func ResolveLiveTimelineEntryLocked(st *state.Store, req TimelineOpenRequest) (TimelineOpenResult, bool) {
	room := st.TimelineRoomLocked(req.RoomID)
	hydrated := room != nil && (room.TimelineHydrated || (room.HistoryStart == state.HistoryReached && !room.LoadingOlder))
	return ResolveTimelineEntryLocked(st, req, hydrated)
}

// ResolveTimelineEntryLocked resolves req against the store when the caller
// already knows whether the live window has been hydrated.
func ResolveTimelineEntryLocked(st *state.Store, req TimelineOpenRequest, hydrated bool) (TimelineOpenResult, bool) {
	result, target, offset := TimelineTargetLocked(st, req)
	if req.Kind != TimelineEntryEvent && !hydrated {
		return result, false
	}
	if target == "" {
		return result, req.Kind != TimelineEntryEvent
	}
	resolve := func(msgs []*state.Message, session uint64) bool {
		idx, err := TimelineTargetIndexLocked(st, req, msgs, target, -1)
		if err != nil {
			result.Err = err
			return true
		}
		if idx < 0 {
			return false
		}
		result.Session = session
		result.ResolveTarget(msgs[idx].EventID, target, offset)
		return true
	}
	if req.Kind == TimelineEntryEvent {
		if ft := st.FocusedTimelines[req.RoomID][req.PaneID]; ft != nil && resolve(ft.Messages, ft.Session) {
			return result, true
		}
	}
	ok := resolve(st.Timelines[req.RoomID], 0)
	return result, ok
}
