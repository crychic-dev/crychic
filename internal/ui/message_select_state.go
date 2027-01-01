// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"maps"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"
)

type selectionTouchState struct {
	active        bool
	fingerID      int
	pointer       core.PointerKind
	anchor        id.EventID
	start         core.Point
	startTime     time.Duration
	holdDelay     time.Duration
	inSelection   bool
	wasSelected   bool
	onText        bool
	hadTextSel    bool
	noDrag        bool
	movedPastSlop bool
	dragged       bool
	holdFired     bool
	holding       bool // true from hold-fire until finger lifts (blocks delayed iOS text selection)
	lastPageY     core.Points
}

// messageSelection holds the selected messages and the press or drag that is
// selecting them. The zero value, before the interface starts, selects
// nothing. UI thread only.
type messageSelection struct {
	back *core.Signal[float32]
	msgs *core.Signal[map[id.EventID]bool]
	on   *core.Signal[bool]
	drag DragSelectController[id.EventID]

	touch          selectionTouchState
	holdTimer      *scopeTimer
	claimedHoldID  int
	hasClaimedHold bool
	textTouchID    int
	hasTextTouch   bool
	activeTextRef  *core.Ref
}

func newMessageSelection(cx *core.Scope) messageSelection {
	return messageSelection{
		back: core.NewSignal(cx, float32(0)),
		msgs: core.NewSignalFunc(cx, map[id.EventID]bool(nil), nil),
		on:   core.NewSignal(cx, false),
	}
}

func (s *messageSelection) started() bool { return s.msgs != nil }

func (s *messageSelection) active() bool { return s.on != nil && s.on.Get() }

func (s *messageSelection) activeUntracked() bool { return s.on != nil && s.on.GetUntracked() }

func (s *messageSelection) contains(evID id.EventID) bool {
	return evID != "" && s.msgs != nil && s.msgs.Get()[evID]
}

func (s *messageSelection) count() int {
	if s.msgs == nil {
		return 0
	}
	return len(s.msgs.Get())
}

// messagesUntracked returns the selected messages; callers must not change
// the map.
func (s *messageSelection) messagesUntracked() map[id.EventID]bool {
	if s.msgs == nil {
		return nil
	}
	return s.msgs.GetUntracked()
}

func (s *messageSelection) dragging() bool { return s.drag.Dragging() }

func (s *messageSelection) dragAnchor() id.EventID { return s.drag.Anchor() }

func (s *messageSelection) set(next map[id.EventID]bool) {
	s.msgs.Set(next)
	s.on.Set(len(next) > 0)
}

// clear drops the selection and ends any press, drag and auto-scroll.
func (s *messageSelection) clear() {
	if s.back != nil {
		s.back.Set(0)
	}
	s.resetTouch()
	s.drag.reset("")
	if len(s.messagesUntracked()) > 0 {
		s.set(nil)
	} else if s.activeUntracked() {
		s.on.Set(false)
	}
}

// toggle selects or deselects evID and reports whether any message stays
// selected; the caller clears the selection when none does.
func (s *messageSelection) toggle(evID id.EventID) bool {
	anchor := s.dragAnchor()
	next := maps.Clone(s.messagesUntracked())
	if next[evID] {
		delete(next, evID)
	} else {
		if next == nil {
			next = make(map[id.EventID]bool, 1)
		}
		next[evID] = true
		anchor = evID
	}
	s.drag.reset(anchor)
	if len(next) == 0 {
		return false
	}
	s.set(next)
	return true
}

// start selects evID alone.
func (s *messageSelection) start(evID id.EventID) {
	s.drag.reset(evID)
	s.set(map[id.EventID]bool{evID: true})
}

func (s *messageSelection) beginDrag(evID id.EventID) {
	s.drag.BeginDrag(evID, s.messagesUntracked())
}

func (s *messageSelection) dragOver(rangeIDs []id.EventID) {
	next := s.drag.Paint(rangeIDs)
	if maps.Equal(s.messagesUntracked(), next) {
		return
	}
	s.msgs.Set(next)
	if len(next) > 0 {
		s.on.Set(true)
	}
}

func (s *messageSelection) endDrag() { s.drag.EndDrag() }

func (s *messageSelection) scrollAt(speed core.Points) (gen uint64, started bool) {
	return s.drag.scrollAt(speed)
}

func (s *messageSelection) scrollStep(gen uint64) (core.Points, bool) {
	return s.drag.scrollStep(gen)
}

func (s *messageSelection) stopScroll() { s.drag.stopScroll() }

func (s *messageSelection) claimTouchHold(fingerID int) {
	s.claimedHoldID = fingerID
	s.hasClaimedHold = true
}

func (s *messageSelection) takeClaimedHold(fingerID int) bool {
	if !s.hasClaimedHold {
		return false
	}
	matched := s.claimedHoldID == fingerID
	s.hasClaimedHold = false
	return matched
}

func (s *messageSelection) markTextTouch(fingerID int) {
	s.textTouchID = fingerID
	s.hasTextTouch = true
}

func (s *messageSelection) takeTextTouch(fingerID int) bool {
	if !s.hasTextTouch {
		return false
	}
	matched := s.textTouchID == fingerID
	s.hasTextTouch = false
	return matched
}

func (s *messageSelection) noteTextSelection(ref *core.Ref, text string) {
	if text != "" {
		s.activeTextRef = ref
		return
	}
	if s.activeTextRef == ref {
		s.activeTextRef = nil
	}
}

func (s *messageSelection) hasTextSelection() bool { return s.activeTextRef != nil }

func (s *messageSelection) isTouchHolding() bool { return s.touch.holding }

func (s *messageSelection) cancelHold() {
	if s.holdTimer != nil {
		s.holdTimer.Cancel()
	}
}

func (s *messageSelection) resetTouch() {
	s.cancelHold()
	s.touch = selectionTouchState{}
	s.hasClaimedHold = false
	s.hasTextTouch = false
}
