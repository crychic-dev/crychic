// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

type chatNavigation struct {
	jumpCancel    context.CancelFunc
	jumpLoading   chatJumpSource
	unreadLanding *chatPinTarget
	jumpBack      []chatJumpBackEntry
}

func (v *chatView) cancelJumpLocked() {
	if v.jumpCancel != nil {
		v.jumpCancel()
		v.jumpCancel = nil
	}
	v.jumpSeq++
	v.jumpLoading = jumpSourceNone
	v.unreadLanding = nil
}

// Fetch on a worker; only the current request can commit its result on the UI
// thread. Room and account resets invalidate the same sequence as a new jump.
func (v *chatView) loadJump(cx *core.Scope, seq uint64, source chatJumpSource, fetch func(context.Context) func()) {
	v.mu.Lock()
	if v.jumpSeq != seq {
		v.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.jumpCancel, v.jumpLoading = cancel, source
	v.mu.Unlock()
	v.syncJumpLoading()
	go func() {
		defer cancel()
		commit := fetch(ctx)
		finish := func() {
			v.mu.Lock()
			if v.jumpSeq != seq {
				v.mu.Unlock()
				return
			}
			v.jumpCancel, v.jumpLoading = nil, jumpSourceNone
			v.mu.Unlock()
			v.syncJumpLoading()
			if commit != nil {
				commit()
			}
		}
		if cx == nil {
			finish()
		} else {
			cx.Post(finish)
		}
	}()
}

func (v *chatView) installJump(model *chatTimelineModel, pin *chatPinTarget, ghost chatGhostSnapshot, animated bool) {
	if !ghost.Active {
		v.cancelJumpSlide()
	}
	v.installModelWith(model, chatInstallOpts{initialPin: pin, animated: animated && !ghost.Active})
	if ghost.Active {
		v.startJumpSlide(ghost)
	}
}

// chatPinTarget describes the destination of a programmatic scroll or room restore.
type chatPinTarget struct {
	end            bool
	rowIndex       int
	viewPos        float32
	viewOffset     core.Points
	followOnSettle bool
}

func bottomPin() *chatPinTarget {
	return &chatPinTarget{end: true, followOnSettle: true}
}

func (v *chatView) setPinLocked(pin *chatPinTarget) {
	if !pin.end {
		v.lastPin = pin
	}
	v.mode = chatModeFreeScroll
	if pin.followOnSettle && v.focusedSession == 0 {
		v.mode = chatModeFollowBottom
	} else if !pin.end && pin.viewPos == 1 && v.model != nil && pin.rowIndex == v.model.UnreadDividerRow {
		v.mode = chatModeUnreadDivider
	}
}

func (v *chatView) scrollList(pin chatPinTarget, animated bool) {
	if pin.end {
		v.ref.ScrollToEnd(animated)
	} else {
		v.ref.ScrollToIndexAt(pin.rowIndex, pin.viewPos, pin.viewOffset, animated)
	}
}

type chatScrollCommand struct {
	pages    int
	nudge    core.Points
	pin      *chatPinTarget
	animated bool
}

func (v *chatView) PageScroll(cx *core.Scope, dir int) {
	if dir != 0 && (v.host == nil || !v.host.chatComposerExpanded()) {
		root := v.rootScope(cx)
		v.executeScroll(chatScrollCommand{pages: dir, animated: root == nil || !root.Env().ReduceMotion()})
	}
}

func (v *chatView) NudgeScroll(deltaY core.Points) bool {
	return deltaY != 0 && v.executeScroll(chatScrollCommand{nudge: deltaY})
}

func (v *chatView) ScrollToIndexAt(rowIdx int, viewPos float32, viewOffset core.Points, animated, followOnSettle bool) {
	v.scrollPin(chatPinTarget{rowIndex: rowIdx, viewPos: viewPos, viewOffset: viewOffset, followOnSettle: followOnSettle}, animated)
}

func (v *chatView) ScrollToEnd(animated, followOnSettle bool) {
	v.scrollPin(chatPinTarget{end: true, followOnSettle: followOnSettle}, animated)
}

func (v *chatView) scrollPin(pin chatPinTarget, animated bool) {
	v.executeScroll(chatScrollCommand{pin: &pin, animated: animated})
}

func (v *chatView) executeScroll(cmd chatScrollCommand) bool {
	v.mu.Lock()
	if cmd.pages == 0 && (v.model.Len() == 0 || (cmd.nudge != 0 && v.viewportH <= 0)) {
		v.mu.Unlock()
		return false
	}
	var ghost chatGhostSnapshot
	var target core.Points
	vpH := v.viewportH
	if pin := cmd.pin; pin != nil {
		v.motion &^= motionMomentum
		pin.rowIndex = max(0, min(pin.rowIndex, v.model.Len()-1))
		v.setPinLocked(pin)
		if cmd.animated {
			if dir := v.farJumpDirectionLocked(*pin); dir != 0 {
				ghost = v.captureJumpGhostLocked(dir)
				cmd.animated = false
			}
		}
	} else {
		v.cancelJumpLocked()
		maxY := max(core.Points(0), v.contentH-vpH)
		target = max(0, v.scrollY+cmd.nudge+core.Points(cmd.pages)*vpH*chatPageFraction)
		if cmd.pages != 0 || v.contentH > 0 {
			target = min(maxY, target)
		}
		if cmd.pages > 0 && maxY-target <= chatAtBottomThreshold && v.focusedSession == 0 {
			v.mode = chatModeFollowBottom
		} else {
			v.mode = chatModeFreeScroll
		}
		if cmd.nudge != 0 {
			v.scrollY = target
		}
	}
	v.mu.Unlock()

	if cmd.pin == nil {
		v.syncJumpLoading()
	}
	if cmd.nudge != 0 {
		v.ref.ScrollBy(core.Point{Y: cmd.nudge})
		return true
	}
	if !ghost.Active {
		v.cancelJumpSlide()
	}
	if cmd.pages != 0 && vpH <= 0 {
		return false
	}
	if cmd.pin != nil && v.dayPill != nil {
		v.dayPill.Hide()
	}
	if v.host != nil {
		v.host.clearMessageSelectionPress()
	}
	if cmd.pin == nil {
		v.ref.ScrollTo(core.Point{Y: target}, cmd.animated)
		return true
	}
	v.scrollList(*cmd.pin, cmd.animated)
	if ghost.Active {
		v.startJumpSlide(ghost)
	}
	v.syncAwayFromBottom()
	return true
}

func (v *chatView) farJumpDirectionLocked(pin chatPinTarget) int {
	limit := v.viewportH * chatMaxAnimatedScreens
	if pin.end {
		if v.viewportH > 0 && v.contentHeightLocked(kit.Pt(v.bindCx, 64))-v.viewportH-v.scrollY > limit {
			return 1
		}
		return 0
	}
	first, last, ok := v.viewableRowRangeLocked()
	farByRows := ok && (pin.rowIndex < first-chatFarJumpGroupThreshold || pin.rowIndex > last+chatFarJumpGroupThreshold)
	target := core.Points(float64(pin.rowIndex)/float64(v.model.Len())) * v.contentHeightLocked(kit.Pt(v.bindCx, 56))
	farByDist := v.viewportH > 0 && math.Abs(float64(target-v.scrollY)) > float64(limit)
	if !farByRows && !farByDist {
		return 0
	}
	if (ok && pin.rowIndex < first) || (farByDist && target < v.scrollY) {
		return -1
	}
	return 1
}

func liveSourceLocked(st *state.Store, rid id.RoomID) chatTimelineSource {
	src, _ := readRoomSourceLocked(st, rid, "")
	src.FocusedSession, src.HasEndFooter = 0, false
	src.snapshotLocked(st, st.Timelines[rid], nil)
	return src
}

func (v *chatView) liveSource(rid id.RoomID) (src chatTimelineSource) {
	v.host.chatStore().WithRLock(func(st *state.Store) { src = liveSourceLocked(st, rid) })
	return src
}

type chatLiveAnchor struct {
	eventID   id.EventID
	offset    core.Points
	estimated id.EventID
}

func (v *chatView) ScrollToBottomAndMarkRead(cx *core.Scope, roomID id.RoomID, animated bool) {
	if roomID != "" {
		v.returnToLive(cx, roomID, nil, animated)
	}
}

// A seamless promotion keeps the visible anchor unless history has caught up.
// An explicit jump to latest always advances the live read position.
func (v *chatView) returnToLive(cx *core.Scope, rid id.RoomID, anchor *chatLiveAnchor, animated bool) bool {
	v.mu.Lock()
	loading, gen := v.roomID == rid && v.phase == phaseLoading, v.roomGen
	v.mu.Unlock()
	if loading {
		// The live bottom needs no history the entry still loads.
		v.cancelEntry()
		v.landResult(v.rootScope(cx), gen, rid, mxmodel.TimelineOpenResult{RoomID: rid, Branch: mxmodel.TimelineLandBottom})
		return true
	}
	var switched bool
	caughtUp := true
	if anchor == nil {
		switched = v.clearFocusedTimeline(rid)
	} else {
		switched, caughtUp = v.promoteFocusedToLive(rid, anchor.eventID)
		// The committed list position can lag the scroll event by one frame.
		if !switched && anchor.estimated != "" && anchor.estimated != anchor.eventID {
			anchor.eventID, anchor.offset = anchor.estimated, 0
			switched, caughtUp = v.promoteFocusedToLive(rid, anchor.eventID)
		}
		if !switched {
			return false
		}
	}
	var latest *state.Message
	var live *chatTimelineModel
	pin := bottomPin()
	if switched {
		live = v.buildModel(v.liveSource(rid))
		if anchor == nil {
			if raw := live.Source.Raw; len(raw) > 0 {
				latest = raw[len(raw)-1]
			}
		} else {
			latest = live.LatestReal
			idx := live.IndexByEventID(anchor.eventID)
			if idx < 0 {
				return false
			}
			if !caughtUp {
				pin = &chatPinTarget{rowIndex: idx, viewOffset: -anchor.offset}
			}
		}
	} else if v.host != nil && v.host.chatStore() != nil {
		v.host.chatStore().WithRLock(func(st *state.Store) {
			if raw := st.Timelines[rid]; len(raw) > 0 {
				latest = cloneMessageSnapshot(raw[len(raw)-1])
			}
		})
	}
	if root := v.rootScope(cx); root != nil && root.Env().ReduceMotion() {
		animated = false
	}
	v.mu.Lock()
	v.focusedSession = 0
	if anchor == nil {
		v.cancelJumpLocked()
	}
	if caughtUp {
		v.clearJumpBackLocked()
	}
	if latest != nil {
		v.lastSeenTailID = latest.EventID
	}
	var ghost chatGhostSnapshot
	if animated && live.Len() > 0 {
		ghost = v.captureJumpGhostLocked(1)
	}
	v.mu.Unlock()
	v.syncJumpBackTop()
	if anchor == nil {
		v.syncJumpLoading()
		if v.unreadJumpedSig != nil {
			v.unreadJumpedSig.Set(false)
		}
	}
	switch {
	case !switched:
		v.ScrollToEnd(animated, true)
	case anchor == nil:
		v.installJump(live, pin, ghost, false)
	default:
		v.installModelWith(live, chatInstallOpts{initialPin: pin})
	}
	if switched {
		v.host.chatStateChanged()
	}
	if latest != nil && (anchor == nil || (caughtUp && v.isChatFocused(cx, rid))) {
		v.markRoomReadUpTo(rid, latest, true)
	}
	return true
}

func (v *chatView) clearFocusedTimeline(roomID id.RoomID) bool {
	if v.host == nil || v.host.chatLocalMatrix() == nil {
		return false
	}
	return v.host.chatLocalMatrix().ClearFocusedTimeline(roomID, v.host.chatPaneID())
}

func (v *chatView) promoteFocusedToLive(roomID id.RoomID, topID id.EventID) (switched, caughtUp bool) {
	if v.host == nil || roomID == "" || topID == "" {
		return false, false
	}
	if svc := v.host.chatLocalMatrix(); svc != nil {
		return svc.PromoteFocusedToLive(roomID, v.host.chatPaneID(), topID)
	}
	return false, false
}
