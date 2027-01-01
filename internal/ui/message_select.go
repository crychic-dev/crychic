// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/mobile"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

func (a *App) selectionFade() core.Style {
	progress := a.selection.back.Get()
	style := core.Style{Opacity: core.Alpha(1 - progress)}
	if progress == 0 {
		style.Transition = kit.TransitionBgOpacity()
	}
	return style
}

func (a *App) hasSelectedMessages() bool {
	return a.selection.active()
}

// messageContentPointerEvents keeps non-text message chrome (reply preview,
// media, reactions, metadata, inline pills) from intercepting clicks in
// selection mode, while selectable text stays reachable on selected rows.
func (a *App) messageContentPointerEvents() core.PointerEvents {
	if a.hasSelectedMessages() {
		return core.PointerEventsNone
	}
	return core.PointerEventsAuto
}

func (a *App) isMessageSelected(evID id.EventID) bool { return a.selection.contains(evID) }

func (a *App) selectedMessageCount() int { return a.selection.count() }

func (a *App) hasSelectedMessagesUntracked() bool { return a.selection.activeUntracked() }

func (a *App) clearMessageSelection() {
	a.selection.clear()
}

func (a *App) toggleMessageSelection(evID id.EventID) {
	if evID == "" || !a.selection.started() {
		return
	}
	if !a.selection.toggle(evID) {
		a.clearMessageSelection()
	}
}

func (a *App) startMessageSelection(cx *core.Scope, evID id.EventID) {
	if evID == "" || !a.selection.started() {
		return
	}
	if cx != nil {
		cx.ClearTextSelection()
		mobile.PlayHaptic(cx, mobile.HapticHeavy)
	}
	a.selection.start(evID)
}

func (a *App) isProgrammaticTimelineScroll() bool {
	return a.chatView != nil && a.chatView.IsProgrammaticScrolling()
}

// beginSelectionDrag starts a press-and-drag selection gesture in selection
// mode. Toggling an unselected message paints selection ON across dragged rows;
// toggling an already-selected message paints selection OFF. It reports whether
// the gesture started, which already toggled evID; when it did not, the press
// is left to toggle the message on its own.
func (a *App) beginSelectionDrag(roomID id.RoomID, evID id.EventID) bool {
	if evID == "" || !a.selection.started() || a.isProgrammaticTimelineScroll() {
		return false
	}
	a.selection.beginDrag(evID)
	a.applySelectionDragRange(roomID, evID)
	return true
}

func (a *App) endSelectionDrag() {
	a.selection.endDrag()
	if len(a.selection.messagesUntracked()) == 0 {
		a.clearMessageSelection()
	}
}

// updateSelectionEdgeScrollWith starts, adjusts, or stops smooth edge
// auto-scrolling when a selection drag is held near the top or bottom margin
// of the timeline.
func (a *App) updateSelectionEdgeScrollWith(cx *core.Scope, localY, viewportH core.Points, onTick func()) {
	if cx == nil {
		a.selection.stopScroll()
		return
	}
	// Only a new edge sweep needs a timer. Pointer moves just change its speed.
	var timer *kit.ScopeTimer
	after := func(delay time.Duration, tick func()) func() bool {
		if timer == nil {
			timer = kit.NewScopeTimer(cx)
		}
		timer.After(delay, tick)
		return func() bool {
			active := timer.Active()
			timer.Cancel()
			return active
		}
	}
	a.selection.drag.UpdateEdgeScroll(localY, viewportH, core.Points(kit.Scale(cx)), after, func(step core.Points) {
		if a.chatView != nil {
			a.chatView.NudgeScroll(step)
		}
	}, onTick)
}

func (a *App) updateTouchSelectionDrag(cx *core.Scope, roomID id.RoomID, pageY core.Points, lastPageY *core.Points) {
	if a.chatView == nil {
		a.selection.stopScroll()
		return
	}
	a.selection.drag.TouchMove(pageY, lastPageY, func(y core.Points) (id.EventID, core.Points, core.Points, bool) {
		if a.chatView == nil {
			return "", 0, 0, false
		}
		return a.chatView.EventIDAtPageY(y)
	}, func(evID id.EventID) {
		a.applySelectionDragRange(roomID, evID)
	}, func(localY, viewportH core.Points, onTick func()) {
		a.updateSelectionEdgeScrollWith(cx, localY, viewportH, onTick)
	})
}

func (a *App) clearMessageSelectionPress() { a.selection.resetTouch() }

const (
	touchSelectHold        = 450 * time.Millisecond
	touchSelectHoldMobile  = 350 * time.Millisecond
	touchSelectSlopSquared = core.Points(64) // 8pt
	mouseSelectSlopSquared = core.Points(36) // 6pt
)

// stopSelectionTouchHold stops TouchStart bubbling from nested long-press
// controls (reaction pills, reply snippets, user/room pills) so the timeline
// does not also arm message selection.
func (a *App) stopSelectionTouchHold(e core.TouchEvent) {
	if e.Phase != core.TouchStart || len(e.Touches) == 0 || a.hasSelectedMessagesUntracked() {
		return
	}
	if e.Touches[0].Pointer == core.PointerTouch {
		e.StopPropagation()
	}
}

// isolateContextMenuTouchHold wraps a nested base.ContextMenu so its touch
// long-press stops bubbling to the enclosing timeline after the menu's own
// touch hold handler has armed.
func (a *App) isolateContextMenuTouchHold(cx *core.Scope, style core.Style, menu core.Node) core.Node {
	return core.View{
		Style:        style,
		TouchPassive: true,
		OnTouch: func(e core.TouchEvent) {
			if !core.Untracked(cx, cx.Env().Desktop) {
				a.stopSelectionTouchHold(e)
			}
		},
		Children: []core.Node{menu},
	}
}

// markSelectableTextTouch records that a pointer sequence began inside
// selectable message text so already-selected rows preserve Telegram Desktop
// and Telegram Mobile partial text selection semantics.
func (a *App) markSelectableTextTouch(e core.TouchEvent) {
	if e.Phase != core.TouchStart || len(e.Touches) == 0 {
		return
	}
	a.selection.markTextTouch(e.Touches[0].ID)
}

func findTouchByID(touches []core.Touch, fingerID int) (core.Touch, bool) {
	for _, t := range touches {
		if t.ID == fingerID {
			return t, true
		}
	}
	return core.Touch{}, false
}

// handleTimelineTouch is the single unified touch/mouse-primary gesture
// observer on the timeline container. It handles:
//   - Telegram Mobile touch: long-press to enter selection & sweep-drag,
//     short-tap anywhere on a row (including large text chunks) to toggle in
//     selection mode, and long-press on selected text reserved for free text
//     selection.
//   - Telegram Desktop mouse: drag across rows to enter/sweep selection,
//     stationary click anywhere on a row (including large plain/rich text) to
//     toggle in selection mode, and intra-row drag on selected text reserved
//     for partial text selection.
func (a *App) handleTimelineTouch(cx *core.Scope, e core.TouchEvent) {
	s := &a.selection
	if !s.started() || len(e.Touches) == 0 {
		s.resetTouch()
		return
	}
	if e.Phase == core.TouchStart {
		onText := s.takeTextTouch(e.Touches[0].ID)
		if s.dragging() {
			a.endSelectionDrag()
		}
		s.resetTouch()
		if len(e.Touches) != 1 || a.chatView == nil {
			return
		}
		t := e.Touches[0]
		evID, ok := a.chatView.ExactEventIDAtPoint(t.PagePosition)
		if !ok || evID == "" {
			return
		}
		inSel := a.hasSelectedMessagesUntracked()
		progScroll := a.isProgrammaticTimelineScroll()
		if !inSel && progScroll {
			return
		}
		wasSel := inSel && a.isMessageSelected(evID)
		isTouch := t.Pointer == core.PointerTouch
		delay := touchSelectHold
		if isMobilePlatform(cx) {
			delay = touchSelectHoldMobile
		}
		s.touch = selectionTouchState{
			fingerID:    t.ID,
			pointer:     t.Pointer,
			anchor:      evID,
			start:       t.PagePosition,
			startTime:   e.Time,
			holdDelay:   delay,
			inSelection: inSel,
			wasSelected: wasSel,
			onText:      onText,
			hadTextSel:  s.hasTextSelection(),
			noDrag:      progScroll,
			lastPageY:   t.PagePosition.Y,
		}
		if isTouch && !progScroll && !(wasSel && onText) {
			// On an already-selected row, reserve long-press over selectable
			// text for free text selection instead of deselecting the row.
			a.armSelectionHold(cx, evID, delay)
		}
		return
	}

	switch e.Phase {
	case core.TouchMove:
		if s.touch.anchor == "" {
			return
		}
		t, ok := findTouchByID(e.Touches, s.touch.fingerID)
		if !ok {
			return
		}
		dx, dy := t.PagePosition.X-s.touch.start.X, t.PagePosition.Y-s.touch.start.Y
		slop := kit.Pt(cx, mouseSelectSlopSquared)
		if s.touch.pointer == core.PointerTouch {
			slop = kit.Pt(cx, touchSelectSlopSquared)
		}
		if dx*dx+dy*dy > slop {
			s.touch.movedPastSlop = true
			s.cancelHold()
		}
	case core.TouchEnd:
		ts := s.touch
		dragging := ts.dragged || s.dragging()
		s.resetTouch()
		if dragging {
			a.endSelectionDrag()
			return
		}
		if ts.anchor == "" || ts.movedPastSlop || !ts.inSelection || ts.hadTextSel || s.hasTextSelection() {
			return
		}
		if ts.pointer == core.PointerTouch && ts.holdDelay > 0 && e.Time >= ts.startTime && e.Time-ts.startTime >= ts.holdDelay {
			return
		}
		if a.chatView != nil {
			a.chatView.boxRef.CancelPress()
		}
		a.toggleMessageSelection(ts.anchor)
	case core.TouchCancel:
		dragging := s.touch.dragged || s.dragging()
		s.resetTouch()
		if dragging {
			a.endSelectionDrag()
		}
	}
}

func (a *App) armSelectionHold(cx *core.Scope, evID id.EventID, delay time.Duration) {
	s := &a.selection
	if s.holdTimer == nil {
		s.holdTimer = kit.NewScopeTimer(cx)
	}
	s.holdTimer.After(delay, func() {
		if s.touch.anchor != evID || s.touch.movedPastSlop || s.hasTextSelection() {
			return
		}
		roomID := a.selectedRoom.GetUntracked()
		if roomID == "" || !a.beginSelectionDrag(roomID, evID) {
			return
		}
		s.touch.holding, s.touch.dragged = true, true
		a.noteInput()
		cx.ClearTextSelection()
		if a.chatView != nil {
			a.chatView.boxRef.CancelPress()
		}
		mobile.PlayHaptic(cx, mobile.HapticHeavy)
	})
}

func (a *App) timelineSelectionResponder(cx *core.Scope) *core.Responder {
	s := &a.selection
	s.holdTimer = kit.NewScopeTimer(cx)
	cx.Cleanup(func() {
		s.resetTouch()
		s.holdTimer = nil
	})
	return &core.Responder{
		Keep: true,
		Claims: []core.TouchClaim{{
			OnMove:  true,
			Capture: true,
			Ask:     a.shouldClaimSelectionDrag,
		}},
		OnGrant: func(e core.ResponderEvent) {
			a.onSelectionResponderGrant(cx, e)
		},
		OnMove: func(e core.ResponderEvent) {
			a.onSelectionResponderMove(cx, e)
		},
		OnRelease: func(core.ResponderEvent) {
			a.onSelectionResponderEnd()
		},
		OnTerminate: func(core.ResponderEvent) {
			a.onSelectionResponderEnd()
		},
	}
}

func (a *App) shouldClaimSelectionDrag(e core.ResponderEvent) bool {
	s := &a.selection
	if a.isProgrammaticTimelineScroll() || a.chatView == nil {
		return false
	}
	if e.Pointer == core.PointerTouch {
		return s.dragging()
	}
	if s.touch.anchor == "" || s.touch.noDrag {
		return false
	}
	if s.touch.inSelection && (!s.touch.wasSelected || !s.touch.onText) && s.touch.movedPastSlop {
		return true
	}
	toID, ok := a.chatView.ExactEventIDAtPoint(e.PagePosition)
	return ok && toID != "" && toID != s.touch.anchor
}

func (a *App) onSelectionResponderGrant(cx *core.Scope, e core.ResponderEvent) {
	s := &a.selection
	roomID := a.selectedRoom.GetUntracked()
	if roomID == "" {
		return
	}
	s.cancelHold()
	if !s.dragging() && s.touch.anchor != "" {
		cx.ClearTextSelection()
		a.beginSelectionDrag(roomID, s.touch.anchor)
	}
	s.touch.dragged = true
	a.updateTouchSelectionDrag(cx, roomID, e.PagePosition.Y, &s.touch.lastPageY)
}

func (a *App) onSelectionResponderMove(cx *core.Scope, e core.ResponderEvent) {
	roomID := a.selectedRoom.GetUntracked()
	if roomID == "" {
		return
	}
	a.updateTouchSelectionDrag(cx, roomID, e.PagePosition.Y, &a.selection.touch.lastPageY)
}

func (a *App) onSelectionResponderEnd() {
	a.endSelectionDrag()
	a.selection.resetTouch()
}

func (a *App) applySelectionDragRange(roomID id.RoomID, toID id.EventID) {
	fromID := a.selection.dragAnchor()
	if roomID == "" || fromID == "" || toID == "" || a.chatView == nil || a.chatView.modelSig == nil {
		return
	}
	model := a.chatView.modelSig.GetUntracked()
	if model == nil || model.Source.RoomID != roomID {
		return
	}
	fromIdx, toIdx := model.IndexByEventID(fromID), model.IndexByEventID(toID)
	if fromIdx < 0 || toIdx < 0 {
		if fromID == toID {
			a.selection.dragOver([]id.EventID{fromID})
		} else {
			a.selection.dragOver([]id.EventID{fromID, toID})
		}
		return
	}
	if fromIdx > toIdx {
		fromIdx, toIdx = toIdx, fromIdx
	}
	rangeIDs := make([]id.EventID, 0, toIdx-fromIdx+1)
	for i := fromIdx; i <= toIdx; i++ {
		if evID := a.chatView.selectableEventID(i); evID != "" {
			rangeIDs = append(rangeIDs, evID)
		}
	}
	a.selection.dragOver(rangeIDs)
}

func (a *App) selectedMessagesChronological(roomID id.RoomID) []*state.Message {
	if a.store == nil || roomID == "" {
		return nil
	}
	sel := a.selection.messagesUntracked()
	if len(sel) == 0 {
		return nil
	}
	var out []*state.Message
	collect := func(tl []*state.Message) {
		for _, m := range tl {
			if m != nil && m.EventID != "" && sel[m.EventID] {
				cp := *m
				out = append(out, &cp)
			}
		}
	}
	if p := a.previewFor(roomID); p != nil {
		collect(p.history.GetUntracked().messages)
	} else {
		withActiveTimelineStore(a, func(st *state.Store) {
			collect(st.ActiveTimelineLocked(roomID, a.paneID))
		})
	}
	return out
}

// deletableSelectedMessages returns the non-redacted selected messages in
// timeline order. Already-redacted tombstones are skipped so selecting across
// a deleted message keeps Delete available; returns nil if any non-redacted
// message cannot be deleted or if no deletable messages remain.
func (a *App) deletableSelectedMessages(roomID id.RoomID) []*state.Message {
	msgs := a.selectedMessagesChronological(roomID)
	if len(msgs) == 0 {
		return nil
	}
	deletable := make([]*state.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.IsRedacted {
			continue
		}
		if !a.canDeleteMessage(m) {
			return nil
		}
		deletable = append(deletable, m)
	}
	if len(deletable) == 0 {
		return nil
	}
	return deletable
}

func (a *App) canDeleteSelectedMessages() bool {
	if a.store == nil || a.selectedMessageCount() == 0 || a.batchDelete.Get().running() {
		return false
	}
	return len(a.deletableSelectedMessages(a.selectedRoom.Get())) > 0
}

type batchDeleteProgress struct{ done, total int }

func (p batchDeleteProgress) running() bool { return p.total > 0 }

func (a *App) deleteSelectedMessages(cx *core.Scope) {
	if a.batchDelete.GetUntracked().running() {
		return
	}
	msgs := a.deletableSelectedMessages(a.selectedRoom.GetUntracked())
	if len(msgs) == 0 {
		return
	}
	if len(msgs) == 1 {
		a.clearMessageSelection()
		a.startDeleteMessage(msgs[0])
		return
	}
	if a.matrix == nil {
		return
	}
	total := len(msgs)
	a.batchDelete.Set(batchDeleteProgress{total: total})
	svc := a.matrix
	go func() {
		var firstErr error
		for i, m := range msgs {
			if err := svc.RedactMessage(context.Background(), m.RoomID, m.EventID, ""); err != nil && firstErr == nil {
				firstErr = err
			}
			done := i + 1
			cx.Post(func() { a.batchDelete.Set(batchDeleteProgress{done: done, total: total}) })
		}
		cx.Post(func() {
			a.batchDelete.Set(batchDeleteProgress{})
			a.clearMessageSelection()
			if firstErr != nil {
				a.showErrorToast(firstErr, locales.ModalDeleteFailed(cx, format.MatrixError(locales.For(cx), firstErr)))
			}
		})
	}()
}

func (a *App) copySelectedConversation(cx *core.Scope) {
	msgs := a.selectedMessagesChronological(a.selectedRoom.GetUntracked())
	if len(msgs) == 0 {
		return
	}
	loc := locales.For(cx)
	lines := make([]string, 0, len(msgs))
	for _, m := range msgs {
		sender := m.SenderName
		if sender == "" {
			sender = string(m.Sender)
		}
		ts := locales.TimeShort(cx, m.Timestamp.Local())
		body := strings.TrimSpace(format.MessageBodyText(loc, m))
		if body == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s [%s]: %s", sender, ts, body))
	}
	if len(lines) > 0 {
		cx.SetClipboard(strings.Join(lines, "\n"))
		a.showToast(locales.MsgSelectCopied(cx, len(msgs)))
	}
	a.clearMessageSelection()
}

func messageSelectedBG(p theme.Roles) core.Color {
	if !p.View.Dark() {
		return p.Accent.Faded(0.11)
	}
	return p.Accent.Faded(0.14)
}

func messageSelectedHoverBG(p theme.Roles) core.Color {
	if !p.View.Dark() {
		return p.Accent.Faded(0.16)
	}
	return p.Accent.Faded(0.19)
}

func (a *App) messageSelectionHeader(cx *core.Scope, width func() core.Points) core.Node {
	canDelete := core.NewMemo(cx, a.canDeleteSelectedMessages)
	canForward := core.NewMemo(cx, a.canForwardSelectedMessages)
	showLabels := core.NewMemo(cx, func() bool {
		if cx.Env().FontScale() > 1.35 {
			return false
		}
		count := 0
		if canDelete.Get() {
			count++
		}
		if canForward.Get() {
			count++
		}
		minW := kit.Pt(cx, 356)
		if count <= 1 {
			minW = kit.Pt(cx, 280)
		}
		return width() >= minW
	})

	deleteAction := selectionAction{
		icon:        lucide.Trash,
		label:       locales.MsgDelete,
		run:         func() { a.deleteSelectedMessages(cx) },
		destructive: true,
	}
	forwardAction := selectionAction{
		icon:      lucide.Forward,
		label:     locales.MsgForward,
		run:       a.forwardSelectedMessages,
		suggested: true,
	}

	return core.View{
		TestID:    "message-selection-header",
		StyleFunc: a.selectionFade,
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			FlexGrow:   1,
			MinWidth:   core.Pt(0),
			Gap:        kit.Pt(cx, 8),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					FlexGrow:   1,
					FlexShrink: core.Shrink(1),
					MinWidth:   core.Pt(0),
					Gap:        kit.Pt(cx, headerTitleGap),
				},
				Children: []core.Node{
					a.adwIconButtonFunc(cx, lucide.X, func() string { return locales.MsgSelectCancel(cx) }, nil, a.clearMessageSelection),
					core.Text{
						ContentFunc:           func() string { return locales.MsgSelectCount(cx, a.selectedMessageCount()) },
						MaxLines:              1,
						MaxFontSizeMultiplier: flexibleChromeMaxFontScale(cx),
						EllipsizeMode:         core.EllipsizeTail,
						Style:                 navigationTitleStyle(cx).Merge(core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}),
					},
					core.Show{
						When: func() bool { return a.batchDelete.Get().running() },
						Then: func(*core.Scope) core.Node {
							return core.View{
								TestID: "message-selection-delete-progress",
								Style:  core.Style{FlexShrink: core.NoShrink},
								Children: []core.Node{nsui.ProgressRing{
									Value: func() float32 {
										progress := a.batchDelete.Get()
										return float32(progress.done) * 100 / float32(progress.total)
									},
									Size: kit.Pt(cx, 18), LineWidth: kit.Pt(cx, 2.2),
									Tint: func() core.Color { return a.roles().Accent },
								}},
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					FlexShrink: core.NoShrink,
					Gap:        kit.Pt(cx, 6),
				},
				Children: []core.Node{
					core.Show{
						When: canDelete.Get,
						Then: func(cx *core.Scope) core.Node {
							return a.selectionHeaderButton(cx, deleteAction, showLabels.Get)
						},
					},
					core.Show{
						When: canForward.Get,
						Then: func(cx *core.Scope) core.Node {
							return a.selectionHeaderButton(cx, forwardAction, showLabels.Get)
						},
					},
				},
			},
		},
	}
}

func (a *App) selectionHeaderButton(cx *core.Scope, action selectionAction, showLabel func() bool) core.Node {
	label := func() string { return action.label(cx) }
	fg := theme.ColorText
	weight := core.FontWeightMedium
	switch {
	case action.suggested:
		fg = theme.ColorOnAccent
		weight = core.FontWeightSemibold
	case action.destructive:
		fg = theme.ColorDanger
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		labeled := showLabel()
		var tip core.Node
		if !labeled {
			tip = a.tooltipFunc(label)
		}
		children := []core.Node{
			core.Icon{
				SVG:   action.icon(),
				Style: core.Style{FontSize: kit.Pt(cx, 15), Color: fg, FlexShrink: core.NoShrink},
			},
		}
		if labeled {
			children = append(children, core.Text{
				ContentFunc:           label,
				MaxLines:              1,
				EllipsizeMode:         core.EllipsizeTail,
				MaxFontSizeMultiplier: kit.ChromeMaxFontScale,
				Style: core.Style{
					FontSize:   kit.Pt(cx, 13),
					FontWeight: weight,
					Color:      fg,
				},
			})
		}
		return base.Button{
			LabelFunc: label,
			Tooltip:   tip,
			HitSlop:   kit.TouchHitSlop(cx, 34),
			OnPress:   func(core.PressEvent) { action.run() },
			StyleFunc: func() core.Style {
				p := a.roles()
				st := core.Style{
					Height:         core.Pt(kit.Pt(cx, 34)),
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Gap:            kit.Pt(cx, 5),
					CornerRadius:   kit.Pt(cx, nsui.RadiusControl),
					BorderCurve:    core.BorderCurveContinuous,
					FlexShrink:     core.NoShrink,
					Cursor:         core.CursorPointer,
					FocusVisible:   nsui.FocusRing(-2),
					Transition:     kit.TransitionBg(),
				}
				if labeled {
					padX := kit.Pt(cx, 10)
					if action.suggested {
						padX = kit.Pt(cx, 12)
					}
					st.Padding = kit.EdgesXY(padX, 0)
				} else {
					st.Width = core.Pt(kit.Pt(cx, 34))
				}
				switch {
				case action.suggested:
					st.Background = p.Accent
					st.Hover = &core.Style{Background: p.AccentHover}
					pressed := &core.Style{Background: p.AccentPressed}
					st.Active, st.Pressed = pressed, pressed
				case action.destructive:
					st.Hover = &core.Style{Background: p.Danger.Faded(0.12)}
					pressed := &core.Style{Background: p.Danger.Faded(0.18)}
					st.Active, st.Pressed = pressed, pressed
				default:
					st.Hover = &core.Style{Background: p.Hover}
					pressed := &core.Style{Background: p.Active}
					st.Active, st.Pressed = pressed, pressed
				}
				return st
			},
			Children: children,
		}
	})
}

func (a *App) messageSelectionBar(cx *core.Scope) core.Node {
	cx.OnBackPressWith(func() bool { return a.handleBack(cx) }, core.BackOptions{
		Takes: func() bool { return a.resolveBack(cx).preview == previewSelection },
		OnProgress: func(event core.BackProgress) {
			progress := float32(0)
			if !cx.Env().ReduceMotion() && (event.Phase == core.BackGestureStart || event.Phase == core.BackGestureMove) {
				progress = event.Progress
			}
			a.selection.back.Set(progress)
		},
	})
	cx.OnKeyWith("mod+c", core.KeyOptions{When: core.KeyAlways}, func() {
		a.copySelectedConversation(cx)
	})

	const minActionWidth, gap = 116, 8
	actions := []selectionAction{
		{icon: lucide.Copy, label: locales.MsgSelectCopy, run: func() { a.copySelectedConversation(cx) }},
		{icon: lucide.Image, label: locales.MsgSelectGenerateImage, run: func() { a.startExportSelectedMessagesImage(cx) }},
	}
	return core.View{
		TestID: "message-selection-bar",
		StyleFunc: func() core.Style {
			side := a.chatComposerSideInset()
			style := a.selectionFade()
			style.Position = core.Relative
			style.FlexShrink = core.NoShrink
			style.Background = theme.ColorView
			style.Padding = core.Edges{Left: side, Top: kit.Pt(cx, 6), Right: side, Bottom: composerBottomGap(cx, false)}
			return style
		},
		Children: []core.Node{
			core.View{
				NoFocus:       true,
				PointerEvents: core.PointerEventsNone,
				Style: core.Style{
					Position:   core.Absolute,
					Top:        core.Pt(0),
					Left:       core.Pt(0),
					Right:      core.Pt(0),
					Height:     core.Pt(1),
					Background: theme.ColorHairline,
				},
			},
			core.LayoutBuilder{
				Style: core.Style{
					Height:         core.Pt(kit.Pt(cx, 46)),
					Direction:      core.Row,
					Gap:            kit.Pt(cx, gap),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				},
				Build: func(cx *core.Scope, box core.LayoutBox) core.Node {
					fitAll := core.NewMemo(cx, func() bool {
						return box.Width() >= core.Points(len(actions))*kit.Pt(cx, minActionWidth)+core.Points(len(actions)-1)*kit.Pt(cx, gap)
					})
					return core.Dynamic(func(cx *core.Scope) core.Node {
						shown := len(actions)
						if !fitAll.Get() {
							shown = 1
						}
						return a.selectionButtons(cx, actions, shown)
					})
				},
			},
		},
	}
}

type selectionAction struct {
	icon        func() *core.SVG
	label       func(*core.Scope) string
	run         func()
	suggested   bool
	destructive bool
}

func (a *App) selectionButtons(cx *core.Scope, actions []selectionAction, shown int) core.Node {
	hitStyle := core.Style{
		Group:          "selection-action",
		Height:         core.Pt(kit.Pt(cx, 44)),
		MinWidth:       core.Pt(kit.Pt(cx, 48)),
		FlexShrink:     core.Shrink(1),
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Cursor:         core.CursorPointer,
		FocusVisible:   nsui.FocusRing(-2),
	}
	var buttons core.Group
	for _, action := range actions[:shown] {
		label := func() string { return action.label(cx) }
		buttons = append(buttons, base.Button{
			LabelFunc: label,
			OnPress:   func(core.PressEvent) { action.run() },
			Style:     hitStyle,
			Children: []core.Node{
				core.View{
					StyleFunc: func() core.Style {
						p := a.roles()
						return core.Style{
							Height:         core.Pt(kit.Pt(cx, 34)),
							Direction:      core.Row,
							AlignItems:     core.AlignCenter,
							JustifyContent: core.JustifyCenter,
							Gap:            kit.Pt(cx, 6),
							Padding:        kit.EdgesXY(kit.Pt(cx, 14), 0),
							CornerRadius:   kit.Pt(cx, nsui.RadiusControl),
							BorderCurve:    core.BorderCurveContinuous,
							Background:     nsui.Alpha(p.Text, 0.08),
							Transition:     kit.TransitionBg(),
							GroupStyle: &core.GroupStyle{
								Hover:  &core.Style{Background: nsui.Alpha(p.Text, 0.12)},
								Active: &core.Style{Background: nsui.Alpha(p.Text, 0.18)},
							},
						}
					},
					Children: []core.Node{
						core.Icon{
							SVG:   action.icon(),
							Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorText, FlexShrink: core.NoShrink},
						},
						core.Text{
							ContentFunc:           label,
							MaxLines:              1,
							EllipsizeMode:         core.EllipsizeTail,
							MaxFontSizeMultiplier: kit.ChromeMaxFontScale,
							Style: core.Style{
								FlexShrink: core.Shrink(1),
								MinWidth:   core.Pt(0),
								FontSize:   kit.Pt(cx, 13),
								FontWeight: core.FontWeightMedium,
								Color:      theme.ColorText,
							},
						},
					},
				},
			},
		})
	}
	if shown < len(actions) {
		var items []core.Node
		for _, action := range actions[shown:] {
			items = append(items, a.adwContextMenuItemFunc(action.icon, func() string { return action.label(cx) }, action.run))
		}
		label := func() string { return locales.ChatMoreActions(cx) }
		menu := a.adwDropdownMenu(
			core.Style{
				Group:          "selection-more",
				Width:          core.Pt(kit.Pt(cx, 44)),
				Height:         core.Pt(kit.Pt(cx, 44)),
				FlexShrink:     core.NoShrink,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Cursor:         core.CursorPointer,
			},
			core.AlignEnd, label, "message-selection-more",
			core.View{
				StyleFunc: func() core.Style {
					p := a.roles()
					return core.Style{
						Width:          core.Pt(kit.Pt(cx, 34)),
						Height:         core.Pt(kit.Pt(cx, 34)),
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
						CornerRadius:   kit.Pt(cx, nsui.RadiusControl),
						BorderCurve:    core.BorderCurveContinuous,
						Background:     nsui.Alpha(p.Text, 0.08),
						Transition:     kit.TransitionBg(),
						GroupStyle: &core.GroupStyle{
							Hover:  &core.Style{Background: nsui.Alpha(p.Text, 0.12)},
							Active: &core.Style{Background: nsui.Alpha(p.Text, 0.18)},
						},
					}
				},
				Children: []core.Node{
					core.Icon{SVG: lucide.EllipsisVertical(), Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorText}},
				},
			},
			items...,
		)
		menu.Tooltip = a.tooltipFunc(label)
		menu.Placement = core.PlaceTop
		menu.StartingStyle = menuEnterStyle(cx, motionFromBelow)
		buttons = append(buttons, menu)
	}
	return buttons
}

const (
	exportCardMinWidth  core.Points = 360
	exportCardMaxWidth  core.Points = 640
	exportCardMaxHeight core.Points = 12000
	exportCardMarginY   core.Points = 48
	exportCardMarginX   core.Points = 64
)
