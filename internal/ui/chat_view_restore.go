// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/ui/kit"
	"errors"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/uiprof"
)

// chatEntryOpen is one OpenTimeline call for a room entry. The room-open
// hold may start it before the switch; the view then adopts it, so a room
// opened after the hold times out never loads twice. UI thread only.
type chatEntryOpen struct {
	room   id.RoomID
	done   bool
	result mxmodel.TimelineOpenResult
	then   func(mxmodel.TimelineOpenResult)
}

func (v *chatView) canOpenTimeline() bool {
	return v.openTimelineFn != nil || (v.host != nil && v.host.chatMatrix() != nil)
}

func (v *chatView) openTimeline(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
	if v.openTimelineFn != nil {
		return v.openTimelineFn(ctx, req)
	}
	return v.host.chatMatrix().OpenTimeline(ctx, req)
}

func (v *chatView) timelineFilter() mxmodel.TimelineFilter {
	return mxmodel.TimelineFilter{
		HideIgnored:    !v.host.chatIgnoredMessagesMode().ShowsPlaceholder(),
		HideJoinLeaves: v.host.chatHidesJoinLeaves(),
		HideDeleted:    v.host.chatHidesDeletedMessages(),
	}
}

// entryRequest is the default entry of rid in this pane. A sibling pane
// keeps its own anchor, never the main pane's persisted one.
func (v *chatView) entryRequest(rid id.RoomID) mxmodel.TimelineOpenRequest {
	paneID := v.host.chatPaneID()
	req := mxmodel.TimelineOpenRequest{
		RoomID:      rid,
		PaneID:      paneID,
		Kind:        mxmodel.TimelineEntryDefault,
		FocusedPane: v.entryFocused(rid),
		Filter:      v.timelineFilter(),
	}
	if paneID != mxmodel.MainPaneID {
		anchor := v.host.chatAnchor(rid)
		req.UsePaneAnchor, req.SavedAnchorID, req.SavedAnchorOffset = true, anchor.event, anchor.offset
	}
	return req
}

// entryFocused judges a room not selected yet as the pane will be once it
// opens there.
func (v *chatView) entryFocused(rid id.RoomID) bool {
	if sig := v.host.chatSelectedRoomSignal(); sig == nil || sig.GetUntracked() == rid {
		return v.isChatFocused(nil, rid)
	}
	if !v.host.chatReadingRoom(rid) || v.host.chatComposerExpanded() {
		return false
	}
	root := v.rootScope(nil)
	return root == nil || root.Env().Lifecycle() == core.LifecycleActive
}

// resolveRequest lands req from memory without a backend call. Without a
// service the store holds all there is, so an entry always resolves.
func (v *chatView) resolveRequest(req mxmodel.TimelineOpenRequest) (mxmodel.TimelineOpenResult, bool) {
	res := mxmodel.TimelineOpenResult{RoomID: req.RoomID}
	store := v.host.chatStore()
	if store == nil {
		return res, false
	}
	var ok bool
	online := v.canOpenTimeline()
	store.WithRLock(func(st *state.Store) {
		if !online && req.Kind == mxmodel.TimelineEntryDefault {
			if ft := st.FocusedTimelines[req.RoomID][req.PaneID]; ft != nil && len(ft.Messages) > 0 {
				res = mxmodel.TimelineOpenResult{
					RoomID:          req.RoomID,
					Session:         ft.Session,
					Branch:          mxmodel.TimelineLandEvent,
					ResolvedEventID: ft.TargetEventID,
					ExactMatch:      ft.TargetEventID != "",
				}
				ok = true
				return
			}
		}
		res, ok = mxmodel.ResolveLiveTimelineEntryLocked(st, req)
		if !ok && !online && req.Kind != mxmodel.TimelineEntryEvent {
			res, ok = localLandingLocked(st, req, st.Timelines[req.RoomID]), true
		}
	})
	return res, ok
}

// localLandingLocked resolves req against raw, the rows already at hand. A
// target outside raw lands at the bottom, except an explicit jump.
func localLandingLocked(st *state.Store, req mxmodel.TimelineOpenRequest, raw []*state.Message) mxmodel.TimelineOpenResult {
	res, target, offset := mxmodel.TimelineTargetLocked(st, req)
	if target == "" {
		return res
	}
	idx, err := mxmodel.TimelineTargetIndexLocked(st, req, raw, target, -1)
	switch {
	case err == nil && idx >= 0:
		res.ResolveTarget(raw[idx].EventID, target, offset)
	case req.Kind == mxmodel.TimelineEntryEvent:
		res.Err = err
		if err == nil {
			res.Err = mxmodel.ErrTimelineTargetNotRendered
		}
	default:
		res.Branch, res.ResolvedEventID, res.ExactMatch, res.AnchorOffset = mxmodel.TimelineLandBottom, "", false, 0
	}
	return res
}

// NeedsTimelineOpen reports whether entering rid has to wait for
// OpenTimeline: it is no preview, a service can open it, and memory cannot
// resolve its landing.
func (v *chatView) NeedsTimelineOpen(rid id.RoomID) bool {
	if v.host == nil || rid == "" || v.host.previewFor(rid) != nil || !v.canOpenTimeline() {
		return false
	}
	_, ok := v.resolveRequest(v.entryRequest(rid))
	return !ok
}

// PrefetchRoom starts rid's entry before the switch; done runs on the UI
// thread when it completes, unless the entry was cancelled or adopted.
func (v *chatView) PrefetchRoom(rid id.RoomID, done func()) {
	v.startEntry(rid, func(mxmodel.TimelineOpenResult) { done() })
}

// cancelPrefetch cancels an entry the view has not adopted.
func (v *chatView) cancelPrefetch() {
	e := v.entry
	if e == nil {
		return
	}
	v.mu.Lock()
	adopted := v.roomID == e.room && v.phase == phaseLoading
	v.mu.Unlock()
	if !adopted {
		v.cancelEntry()
	}
}

func (v *chatView) startEntry(rid id.RoomID, then func(mxmodel.TimelineOpenResult)) {
	v.cancelEntry()
	req := v.entryRequest(rid)
	e := &chatEntryOpen{room: rid, then: then}
	v.entry = e
	svc := v.host.chatMatrix()
	deliver := func(res mxmodel.TimelineOpenResult) {
		if v.entry != e {
			return
		}
		if v.host.chatMatrix() != svc {
			v.entry = nil
			return
		}
		e.done, e.result = true, res
		if e.then != nil {
			e.then(res)
		}
	}
	root := v.rootScope(nil)
	if root == nil {
		deliver(v.openTimeline(context.Background(), req))
		return
	}
	if v.entryOp == nil || v.entryOp.Scope != root {
		v.entryOp = kit.NewScopedOp(root)
	}
	kit.StartScopedOp(v.entryOp, 0, func(ctx context.Context) (mxmodel.TimelineOpenResult, error) {
		return v.openTimeline(ctx, req), nil
	}, func(res mxmodel.TimelineOpenResult, _ error) { deliver(res) })
}

func (v *chatView) cancelEntry() {
	if v.entryOp != nil {
		v.entryOp.Cancel()
	}
	v.entry = nil
}

// EnterRoom switches the view to rid. showRoom calls it inside its batch, so
// the list goes from the previous room's rows straight to rid's rows, or to
// rid's loading state, in one commit.
func (v *chatView) EnterRoom(cx *core.Scope, rid id.RoomID) {
	v.enterRoom(cx, rid)
}

func (v *chatView) enterRoom(cx *core.Scope, rid id.RoomID) {
	gen := v.resetRoom(rid)
	if rid == "" || v.host == nil || v.host.chatStore() == nil {
		v.publishSignals()
		return
	}
	root := v.rootScope(cx)
	if p := v.host.previewFor(rid); p != nil {
		model := v.buildModel(previewSource(p.history.GetUntracked(), rid))
		v.beginLanding(root, gen, model, bottomPin(), mxmodel.TimelineOpenResult{RoomID: rid})
		return
	}
	land := func(res mxmodel.TimelineOpenResult) {
		v.entry = nil
		v.landResult(root, gen, rid, res)
	}
	if e := v.entry; e != nil {
		if e.done {
			land(e.result)
			return
		}
		e.then = land
		v.setLoading(gen)
		return
	}
	if res, ok := v.resolveRequest(v.entryRequest(rid)); ok {
		v.landResult(root, gen, rid, res)
		return
	}
	v.setLoading(gen)
	v.startEntry(rid, land)
}

func (v *chatView) setLoading(gen uint64) {
	v.mu.Lock()
	current := v.roomGen == gen && v.phase == phaseEmpty
	if current {
		v.phase = phaseLoading
	}
	v.mu.Unlock()
	if current {
		v.publishSignals()
	}
}

// landResult lands an entry result. A cancelled entry lost the pane to a
// jump, which lands the room itself; otherwise the room still needs rows,
// so it lands at the live bottom.
func (v *chatView) landResult(cx *core.Scope, gen uint64, rid id.RoomID, res mxmodel.TimelineOpenResult) {
	v.mu.Lock()
	current, jumping := v.roomGen == gen && v.roomID == rid, v.jumpCancel != nil
	v.mu.Unlock()
	if !current || v.host == nil || v.host.chatStore() == nil {
		return
	}
	if errors.Is(res.Err, context.Canceled) {
		if jumping {
			return
		}
		res = mxmodel.TimelineOpenResult{RoomID: rid, Branch: mxmodel.TimelineLandBottom}
	}
	if res.Err != nil {
		v.prof.Record(uiprof.ActorUI, "room.open_failed", string(rid), map[string]any{"err": res.Err.Error()})
	}
	compiled := v.resultModel(rid, res, true)
	v.beginLanding(cx, gen, compiled.model, landingPin(compiled.model, res), res)
}

type chatResultModel struct {
	model   *chatTimelineModel
	cleared bool
}

// resultModel compiles the window res landed in. Only a room landing
// freezes the unread divider, and only from a result, never from a stub.
func (v *chatView) resultModel(rid id.RoomID, res mxmodel.TimelineOpenResult, freezeDivider bool) chatResultModel {
	v.mu.Lock()
	if freezeDivider {
		v.dividerRoom, v.divider = rid, chatUnreadDivider(res.UnreadDivider)
	}
	prev := v.model
	v.mu.Unlock()
	paneID := v.host.chatPaneID()
	var src chatTimelineSource
	stale := false
	v.host.chatStore().WithRLock(func(st *state.Store) {
		src, _ = readRoomSourceLocked(st, rid, paneID)
		if res.Session == 0 && src.FocusedSession != 0 {
			stale = true
			return
		}
		src.snapshotLocked(st, st.ActiveTimelineLocked(rid, paneID), prev)
	})
	cleared := false
	if stale {
		cleared = v.clearFocusedTimeline(rid)
		src = v.liveSource(rid)
	}
	return chatResultModel{model: v.buildModel(src), cleared: cleared}
}

// landModel lands a model compiled elsewhere, resolving the landing from
// the rows it holds.
func (v *chatView) landModel(cx *core.Scope, model *chatTimelineModel) {
	rid := model.Source.RoomID
	v.cancelEntry()
	v.mu.Lock()
	same, gen := v.roomID == rid, v.roomGen
	v.mu.Unlock()
	if !same {
		gen = v.resetRoom(rid)
	}
	res := mxmodel.TimelineOpenResult{RoomID: rid, Branch: mxmodel.TimelineLandBottom}
	switch {
	case model.Source.FocusedSession != 0:
		res.Branch, res.Session, res.ResolvedEventID = mxmodel.TimelineLandEvent, model.Source.FocusedSession, model.Source.FocusTargetID
	case v.host != nil && v.host.previewFor(rid) == nil && v.host.chatStore() != nil:
		req := v.entryRequest(rid)
		v.host.chatStore().WithRLock(func(st *state.Store) { res = localLandingLocked(st, req, model.Source.Raw) })
		v.mu.Lock()
		v.dividerRoom, v.divider = rid, chatUnreadDivider(res.UnreadDivider)
		v.mu.Unlock()
		model = v.buildModel(model.Source)
	}
	v.beginLanding(v.rootScope(cx), gen, model, landingPin(model, res), res)
}

// landingPin places a landing. A saved anchor keeps its offset only when it
// matched exactly; a neighbour that replaced it lands at its top.
func landingPin(model *chatTimelineModel, res mxmodel.TimelineOpenResult) *chatPinTarget {
	idx := -1
	if res.ResolvedEventID != "" {
		idx = model.IndexByEventID(res.ResolvedEventID)
	}
	switch res.Branch {
	case mxmodel.TimelineLandSavedAnchor:
		if idx >= 0 {
			pin := &chatPinTarget{rowIndex: idx}
			if res.ExactMatch {
				pin.viewOffset = -core.Points(res.AnchorOffset)
			}
			return pin
		}
	case mxmodel.TimelineLandUnreadDivider:
		if pin := dividerPinTarget(model, res.ResolvedEventID); pin != nil {
			return pin
		}
	case mxmodel.TimelineLandEvent:
		if idx >= 0 {
			return &chatPinTarget{rowIndex: idx, viewPos: 0.4}
		}
	}
	return bottomPin()
}

// beginLanding installs the landing rows. With a measured viewport they go
// with their pin in one batch; before the first layout they stay hidden
// until OnLayout pins them.
func (v *chatView) beginLanding(cx *core.Scope, gen uint64, model *chatTimelineModel, pin *chatPinTarget, res mxmodel.TimelineOpenResult) {
	v.mu.Lock()
	if v.roomGen != gen {
		v.mu.Unlock()
		return
	}
	v.focusedSession = model.Source.FocusedSession
	if model.LatestReal != nil {
		v.lastSeenTailID = model.LatestReal.EventID
	}
	if v.motion != 0 {
		v.landing = nil
		v.phase = phaseLive
		v.mode = chatModeFreeScroll
		v.mu.Unlock()
		v.installModel(model, false)
		v.afterLive()
		return
	}
	v.landing = &chatLanding{result: res, pin: pin}
	v.phase = phaseLanding
	ready := v.viewportReady
	v.mu.Unlock()
	switch {
	case model.Len() == 0:
		// An empty room never gets a list report to settle on.
		v.installModel(model, false)
		v.finishLanding(cx, gen)
	case !ready:
		v.installModel(model, false)
	default:
		v.pinLanding(cx, gen, model)
	}
}

// pinLanding hands the pin to the list, then settles on the next tick:
// switching between rooms with the same visible rows, or a short room at
// offset 0, may bring no list report at all. A report that comes first
// settles sooner.
func (v *chatView) pinLanding(cx *core.Scope, gen uint64, model *chatTimelineModel) {
	v.mu.Lock()
	l := v.landing
	if v.roomGen != gen || v.phase != phaseLanding || l == nil || l.pinned {
		v.mu.Unlock()
		return
	}
	l.pinned = true
	if model == nil {
		model = v.model
	}
	rid := v.roomID
	markRead := l.result.MarkReadOnLand && v.motion == 0
	var readRes mxmodel.TimelineOpenResult
	if markRead {
		readRes = l.result
		l.result.MarkReadOnLand = false
	}
	v.mu.Unlock()
	v.installModelWith(model, chatInstallOpts{initialPin: l.pin})
	if markRead {
		v.markLandingRead(cx, rid, model, readRes)
	}
	postCx := v.rootScope(cx)
	if postCx == nil {
		v.finishLanding(nil, gen)
		return
	}
	postCx.Post(func() { v.finishLanding(postCx, gen) })
}

// finishLanding makes the room live, then does what landing held: the read
// the result asked for, the list's edge requests, store updates and the
// background warm-up.
func (v *chatView) finishLanding(cx *core.Scope, gen uint64) {
	v.mu.Lock()
	l := v.landing
	if v.roomGen != gen || v.phase != phaseLanding || l == nil || (!l.pinned && v.model.Len() > 0) {
		v.mu.Unlock()
		return
	}
	v.landing, v.phase = nil, phaseLive
	rid, model, inMotion := v.roomID, v.model, v.motion != 0
	v.mu.Unlock()
	v.prof.Record(uiprof.ActorUI, "scroll.restore", string(rid), map[string]any{
		"branch": int(l.result.Branch), "resolved": string(l.result.ResolvedEventID),
		"exact": l.result.ExactMatch, "msg_count": model.Len(),
	})
	v.publishSignals()
	if l.result.MarkReadOnLand && !inMotion {
		v.markLandingRead(cx, rid, model, l.result)
	}
	v.scheduleSync()
	v.afterLive()
}

// markLandingRead reads the room the result landed at its bottom. An empty
// window has no event to receipt; a nil message still clears it.
func (v *chatView) markLandingRead(cx *core.Scope, rid id.RoomID, model *chatTimelineModel, res mxmodel.TimelineOpenResult) {
	if v.host == nil || model == nil || v.host.previewFor(rid) != nil || !v.isChatFocused(cx, rid) {
		return
	}
	svc := v.host.chatLocalMatrix()
	if svc == nil {
		return
	}
	var msg *state.Message
	if target := res.MarkReadEventID; target != "" {
		if idx := state.MessageIndexInSlice(model.Source.Raw, target); idx >= 0 {
			msg = model.Source.Raw[idx]
		} else if store := v.host.chatStore(); store != nil {
			store.WithRLock(func(st *state.Store) {
				if live := st.Timelines[rid]; len(live) > 0 {
					if idx := state.MessageIndexInSlice(live, target); idx >= 0 {
						msg = cloneMessageSnapshot(live[idx])
					}
				}
			})
		}
		if msg == nil {
			return
		}
	}
	if svc.AdvanceReadPosition(context.Background(), rid, v.host.chatPaneID(), msg, true) {
		v.host.chatStateChanged()
	}
}

// afterLive runs the list's edge requests and the warm-up unless the push
// transition still runs; onTransitionEnded runs them then.
func (v *chatView) afterLive() {
	if v.host != nil && v.host.chatTransitioning() {
		return
	}
	v.resumeLoads()
	v.warmRoom()
}

// onTransitionEnded flushes what the push transition held.
func (v *chatView) onTransitionEnded() {
	v.mu.Lock()
	live := v.phase == phaseLive
	v.mu.Unlock()
	v.scheduleSync()
	if live {
		v.resumeLoads()
		v.warmRoom()
	}
}

// warmRoom starts the background work of the live room once. Leaving the
// room cancels it.
func (v *chatView) warmRoom() {
	if v.host == nil {
		return
	}
	v.mu.Lock()
	rid := v.roomID
	started := rid == "" || v.phase != phaseLive || v.warmCancel != nil
	v.mu.Unlock()
	if started || v.host.previewFor(rid) != nil {
		return
	}
	fn := v.warmRoomFn
	if fn == nil {
		svc := v.host.chatMatrix()
		if svc == nil {
			return
		}
		fn = svc.WarmRoomBackground
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.mu.Lock()
	if v.roomID != rid || v.warmCancel != nil {
		v.mu.Unlock()
		cancel()
		return
	}
	v.warmCancel = cancel
	v.mu.Unlock()
	go fn(ctx, rid)
}

func (v *chatView) messages(cx *core.Scope) locales.Messages {
	if root := v.rootScope(cx); root != nil {
		return locales.For(root)
	}
	return locales.In("")
}

type chatInstallOpts struct {
	keepBottom bool
	initialPin *chatPinTarget
	animated   bool
}

func (v *chatView) installModel(model *chatTimelineModel, keepBottom bool) {
	v.installModelWith(model, chatInstallOpts{keepBottom: keepBottom})
}

func (v *chatView) installModelWith(model *chatTimelineModel, opts chatInstallOpts) {
	transitioning := v.host != nil && v.host.chatTransitioning()
	v.mu.Lock()
	v.model = model
	v.lastReadRow, v.lastLiveCheck = "", ""
	if model != nil {
		v.lastStamp = stampFromSource(model.Source)
	}
	pin := opts.initialPin
	if pin != nil && model.Len() > 0 && (pin.end || (pin.rowIndex >= 0 && pin.rowIndex < model.Len())) {
		v.setPinLocked(pin)
	} else {
		pin = nil
		if opts.keepBottom && v.focusedSession == 0 {
			v.mode = chatModeFollowBottom
		}
	}
	var load func()
	if !transitioning {
		load = v.topLoadLocked(true)
	}
	v.mu.Unlock()
	v.publishSignals()
	if pin != nil {
		v.scrollList(*pin, opts.animated)
	}
	if load != nil {
		load()
	}
}

// core.List releases a scroll target once the viewport has been measured.
// A preview above the restored divider can still grow after that first pass.
func (v *chatView) onPreviewShown(msg *state.Message) {
	if msg == nil {
		return
	}
	v.mu.Lock()
	if v.mode != chatModeUnreadDivider || !v.hasPlatformScroll || v.motion != 0 || v.roomID != msg.RoomID || v.model == nil {
		v.mu.Unlock()
		return
	}
	divider := v.model.UnreadDividerRow
	row := v.model.IndexByEventID(msg.EventID)
	v.mu.Unlock()
	if row >= 0 && row < divider {
		v.ref.ScrollToIndexAt(divider, 1, 0, false)
	}
}

func dividerPinTarget(model *chatTimelineModel, resolved id.EventID) *chatPinTarget {
	idx := model.UnreadDividerRow
	if idx < 0 {
		idx = model.IndexByEventID(resolved)
	}
	if idx < 0 {
		return nil
	}
	return &chatPinTarget{rowIndex: idx, viewPos: 1.0}
}

func (v *chatView) applyUnreadAutoFollow(cx *core.Scope, gen uint64, rid id.RoomID) {
	if v.host == nil || v.host.chatStore() == nil {
		return
	}
	var unread int
	var lastReadEvID id.EventID
	v.host.chatStore().WithRLock(func(st *state.Store) {
		unread, lastReadEvID = st.UnreadSummaryLocked(rid)
	})
	if unread == 0 {
		return
	}
	if unread < chatAutoFollowMaxUnread {
		v.ScrollToBottomAndMarkRead(cx, rid, true)
		return
	}
	v.mu.Lock()
	if v.roomGen != gen || v.model == nil {
		v.mu.Unlock()
		return
	}
	lastReadIdx := v.model.IndexByEventID(lastReadEvID)
	v.mu.Unlock()
	if lastReadIdx >= 0 {
		v.ScrollToIndexAt(lastReadIdx, 1.0, 0, false, false)
	}
}

// OnFocusRegained applies the < 8 auto-follow vs >= 8 boundary rule when
// Crychic regains window focus while resting at the bottom.
func (v *chatView) OnFocusRegained(cx *core.Scope, rid id.RoomID) {
	if rid == "" {
		return
	}
	v.mu.Lock()
	if v.roomID == rid {
		v.lastReadRow = ""
	}
	if v.roomID != rid || v.phase != phaseLive || !v.isFollowBottomLocked() || v.motion != 0 {
		v.mu.Unlock()
		return
	}
	gen := v.roomGen
	v.mu.Unlock()
	v.applyUnreadAutoFollow(cx, gen, rid)
}

func (v *chatView) HasJumpedToUnread() bool {
	return v.unreadJumpedSig != nil && v.unreadJumpedSig.Get()
}

// JumpToFirstUnread keeps the rows on screen while a window around the read
// marker loads; memory answers at once when it holds the marker.
func (v *chatView) JumpToFirstUnread(cx *core.Scope, rid id.RoomID, animated bool) {
	v.mu.Lock()
	model, live := v.model, v.phase == phaseLive
	v.mu.Unlock()
	if !live || model.Len() == 0 || model.Source.RoomID != rid || v.host == nil || v.host.chatStore() == nil {
		return
	}
	req := v.entryRequest(rid)
	req.Kind = mxmodel.TimelineEntryUnread
	if res, ok := v.resolveRequest(req); ok {
		v.landUnread(cx, rid, res, animated)
		return
	}
	postCx := v.rootScope(cx)
	if postCx == nil || !v.canOpenTimeline() {
		return
	}
	v.mu.Lock()
	v.cancelJumpLocked()
	seq := v.jumpSeq
	v.mu.Unlock()
	v.loadJump(postCx, seq, jumpSourceMessage, func(ctx context.Context) func() {
		res := v.openTimeline(ctx, req)
		return func() { v.landUnread(postCx, rid, res, false) }
	})
}

func (v *chatView) landUnread(cx *core.Scope, rid id.RoomID, res mxmodel.TimelineOpenResult, animated bool) {
	v.mu.Lock()
	cur, session, live := v.model, v.focusedSession, v.phase == phaseLive && v.roomID == rid
	v.mu.Unlock()
	switch {
	case !live || errors.Is(res.Err, context.Canceled):
		return
	case res.Err != nil:
		v.host.showToast(v.messages(cx).ChatUnreadLoadFailed())
		return
	case res.Branch != mxmodel.TimelineLandUnreadDivider || res.ResolvedEventID == "":
		v.ScrollToBottomAndMarkRead(cx, rid, animated)
		return
	}
	model, cleared := cur, false
	if res.Session != session || cur.IndexByEventID(res.ResolvedEventID) < 0 {
		compiled := v.resultModel(rid, res, false)
		model, cleared = compiled.model, compiled.cleared
	}
	if model.UnreadDividerRow < 0 && res.UnreadDivider.AfterID != "" {
		v.mu.Lock()
		v.dividerRoom, v.divider = rid, chatUnreadDivider(res.UnreadDivider)
		v.mu.Unlock()
		model = v.buildModel(model.Source)
	}
	v.landAtUnread(model, unreadRowAfter(model, res.UnreadDivider.AfterID, res.ResolvedEventID), animated && model == cur)
	if cleared {
		v.host.chatStateChanged()
	}
}

func unreadRowAfter(model *chatTimelineModel, marker, resolved id.EventID) int {
	if idx := state.MessageIndexInSlice(model.Source.Raw, marker); idx >= 0 {
		return firstUnreadRow(model, idx+1)
	}
	if model.UnreadDividerRow >= 0 {
		return model.UnreadDividerRow
	}
	return max(0, model.IndexByEventID(resolved))
}

func firstUnreadRow(model *chatTimelineModel, start int) int {
	for i := start; i < len(model.Source.Raw); i++ {
		m := model.Source.Raw[i]
		if m == nil || m.IsPending {
			continue
		}
		if row := model.IndexByEventID(m.EventID); row >= 0 {
			if row > 0 && row-1 == model.UnreadDividerRow {
				return row - 1
			}
			return row
		}
	}
	return model.Len() - 1
}

func (v *chatView) landAtUnread(model *chatTimelineModel, row int, animated bool) {
	if row < 0 {
		return
	}
	v.mu.Lock()
	v.cancelJumpLocked()
	v.focusedSession = model.Source.FocusedSession
	pin := &chatPinTarget{rowIndex: row}
	v.unreadLanding = pin
	same := model == v.model
	v.mu.Unlock()
	if same {
		v.ScrollToIndexAt(row, 0, 0, animated && (v.bindCx == nil || !v.bindCx.Env().ReduceMotion()), false)
		v.finishUnreadLanding()
	} else {
		v.installModelWith(model, chatInstallOpts{initialPin: pin})
	}
}

// Only the rows visible at the destination count, never intermediate frames
// of an animated jump or an estimated range of unmeasured rows.
func (v *chatView) finishUnreadLanding() {
	v.mu.Lock()
	first, last, ok := v.reportedRowRangeLocked()
	atEnd := last == v.model.Len()-1
	if v.unreadLanding == nil || !ok ||
		first > v.unreadLanding.rowIndex || (first < v.unreadLanding.rowIndex && !atEnd) {
		v.mu.Unlock()
		return
	}
	v.unreadLanding = nil
	rid := v.roomID
	bottom := v.focusedSession == 0 && atEnd
	msg := v.model.lastReadMessage(first, last)
	if bottom {
		v.mode = chatModeFollowBottom
		v.clearJumpBackLocked()
	}
	v.mu.Unlock()
	if v.unreadJumpedSig != nil {
		v.unreadJumpedSig.Set(!bottom)
	}
	v.syncAwayFromBottom()
	v.syncJumpBackTop()
	v.markRoomReadUpTo(rid, msg, bottom)
}

func (v *chatView) focusedContinuesReading(roomID id.RoomID, model *chatTimelineModel) bool {
	if model.UnreadDividerRow >= 0 {
		return true
	}
	if v.host == nil || v.host.chatStore() == nil {
		return false
	}
	var readID id.EventID
	v.host.chatStore().WithRLock(func(st *state.Store) { readID = st.ReadPositions[roomID].EventID })
	return model.IndexByEventID(readID) >= 0
}
