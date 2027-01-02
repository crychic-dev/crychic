// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/base/textview/highlight"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// openThread shows the thread at root in roomID: in the right sidebar on wide
// windows, else in place of the chat.
func (a *App) openThread(roomID id.RoomID, root id.EventID) {
	if roomID == "" || root == "" || a.isReadOnlyRoom(roomID) {
		return
	}
	if a.selectedRoom.GetUntracked() != roomID {
		a.navigateRoom(roomID)
	}
	a.closeThreadNotification(roomID, root)
	if a.threadRoot.GetUntracked() == root {
		a.rightPane.Set("thread")
		return
	}
	a.closeThread()
	a.threadComposer.restoreDraft(a.composerDraft(composerTarget{Room: roomID, Thread: root}))
	a.threadRoot.Set(root)
	a.rightPane.Set("thread")
	if a.matrix == nil {
		a.store.WithTrackedLock(func(st *state.Store) { st.OpenThreadLocked(roomID, a.paneID, root) })
	} else {
		svc := a.matrix
		paneID := a.paneID
		go func() {
			err := svc.OpenThread(context.Background(), roomID, paneID, root)
			a.postToApp(func(cx *core.Scope) {
				// The pane can close before the worker even acquires its hold.
				p := a.panes[paneID]
				if p == nil || p.matrix != svc || p.selectedRoom.GetUntracked() != roomID || p.threadRoot.GetUntracked() != root {
					svc.CloseThread(roomID, paneID, root)
					return
				}
				if _, ignored := mxerr.IgnoredSender(err); ignored {
					p.showToast(locales.MsgIgnored(cx))
				}
			})
		}()
	}
}

func (a *App) closeThread() {
	root := a.threadRoot.GetUntracked()
	if root == "" {
		return
	}
	rid := a.selectedRoom.GetUntracked()
	a.threadComposer.release()
	if a.lastComposer == a.threadComposer {
		a.lastComposer = nil
	}
	a.threadComposer.restoreDraft(composerDraft{})
	a.threadNearBottom.Set(false)
	a.threadRoot.Set("")
	if a.rightPane.GetUntracked() == "thread" {
		a.rightPane.Set("")
	}
	if svc := a.localMatrix(); svc != nil {
		svc.CloseThread(rid, a.paneID, root)
	}
}

// threadPageOpen reports whether the open thread replaces the chat, as it
// does on windows too narrow for the right sidebar.
func (a *App) threadPageOpen() bool {
	return a.threadRoot != nil && a.threadRoot.Get() != "" && !a.allowsRightPane()
}

// threadPage is the open thread shown in place of the chat, with a header
// that leads back to it.
func (a *App) threadPage(cx *core.Scope, chat *core.Ref) core.Node {
	page := new(core.Ref)
	cx.OnBackPressWith(func() bool { return a.handleBack(cx) }, core.BackOptions{
		Takes: func() bool { return a.resolveBack(cx).preview == previewThread },
		Preview: func() (*core.Ref, *core.Ref, *core.Ref) {
			if cx.Env().ReduceMotion() {
				return nil, nil, nil
			}
			return page, chat, nil
		},
		Previewed: a.closeThread,
	})
	return core.View{
		Ref:    page,
		TestID: "thread-page",
		Style: core.Style{
			FlexGrow:   1,
			MinWidth:   core.Pt(0),
			Direction:  core.Column,
			Background: theme.ColorView,
		},
		Children: []core.Node{
			core.View{
				StyleFunc: func() core.Style {
					padLeft := kit.Pt(cx, kit.HeaderBackInset)
					if a.verticalBar.holdsBack() {
						padLeft = kit.Pt(cx, 16)
					}
					return core.Style{
						Height:      core.Pt(kit.Pt(cx, kit.HeaderBarHeight)),
						FlexShrink:  core.NoShrink,
						Direction:   core.Row,
						AlignItems:  core.AlignCenter,
						Gap:         kit.Pt(cx, 8),
						Padding:     core.Edges{Left: padLeft, Right: kit.Pt(cx, 16)},
						Borders:     core.Edges{Bottom: 1},
						BorderColor: theme.ColorHairline,
					}
				},
				Children: []core.Node{
					core.Show{
						When: func() bool { return !a.verticalBar.holdsBack() },
						Then: func(cx *core.Scope) core.Node {
							return kit.IconButton(cx,
								func() *core.SVG { return lucide.ArrowLeft() },
								func() string { return locales.ThreadBack(cx) },
								nil,
								a.closeThread)
						},
					},
					paneTitle(cx, func() string { return locales.ThreadTitle(cx) }),
				},
			},
			a.threadPaneBody(cx),
		},
	}
}

// threadStatus is what the thread pane follows of the open thread; it is zero
// while the thread is not in the store.
type threadStatus struct {
	session, rev           uint64
	loadingOlder, hasOlder bool
}

func (a *App) openThreadStatus() threadStatus {
	rid, root := a.selectedRoom.Get(), a.threadRoot.Get()
	return readThreads(a, func(st *state.Store) threadStatus {
		tt := st.ThreadTimelines[rid][root]
		if tt == nil {
			return threadStatus{}
		}
		return threadStatus{session: tt.Session, rev: tt.Rev, loadingOlder: tt.LoadingOlder, hasOlder: tt.HistoryStart != state.HistoryReached}
	})
}

// threadPaneBody lists the open thread's root and replies above its composer.
func (a *App) threadPaneBody(cx *core.Scope) core.Node {
	highlighter := highlight.New(cx)
	scrollRef := new(core.Ref)
	threadViewportW := core.NewSignal(cx, core.Points(0))
	timeline := core.NewSignal(cx, &chatTimelineModel{})
	toggleGroup := func(first id.EventID) { timeline.Set(timeline.GetUntracked().toggleGroup(first)) }
	rowAt := func(i int) chatRow {
		rows := timeline.Get().Rows
		if i < 0 || i >= len(rows) {
			return chatRow{}
		}
		return rows[i]
	}
	thread := core.NewMemo(cx, a.openThreadStatus)
	bottomThreshold := kit.Pt(cx, 48)
	nearBottom := a.threadNearBottom
	nearBottom.Set(true)
	a.threadTimeline = timeline
	cx.Cleanup(func() {
		if a.threadTimeline == timeline {
			a.threadTimeline = nil
			nearBottom.Set(false)
		}
	})
	motion := core.NewSignal(cx, chatMotionMask(0))
	motionHeld := func() bool { return motion.Get() != 0 }
	cx.WatchScroll(func() *core.Ref { return scrollRef }, func(e core.ScrollEvent) {
		if e.Size.Width > 0 && threadViewportW.GetUntracked() != e.Size.Width {
			threadViewportW.Set(e.Size.Width)
		}
	})
	var lastSession uint64
	var lastRead id.EventID
	// markRead sends a thread receipt for the newest reply while the user is
	// at the end of the thread.
	markRead := func(rid id.RoomID, root id.EventID, msgs []*state.Message) {
		if a.matrix == nil || !a.readingThread(rid, root) {
			return
		}
		for i := len(msgs) - 1; i >= 0; i-- {
			m := msgs[i]
			if m == nil || m.ThreadRoot != root || !isRealPersistableEvent(m) {
				continue
			}
			if m.EventID != lastRead {
				lastRead = m.EventID
				a.matrix.MarkThreadRead(context.Background(), rid, root, m.EventID)
			}
			return
		}
	}

	core.Watch(cx, func() id.EventID {
		target := a.highlightedEvent.Get()
		if target != "" && timeline.Get().IndexByEventID(target) >= 0 {
			return target
		}
		return ""
	}, func(target id.EventID) {
		if target == "" {
			return
		}
		current := timeline.GetUntracked()
		if revealed := current.revealEvent(target); revealed != current {
			timeline.Set(revealed)
			scrollRef.ScrollToIndexAt(revealed.IndexByEventID(target), 0.4, 0, false)
		}
	})

	core.Watch(cx, func() bool { return a.readingThread(a.selectedRoom.Get(), a.threadRoot.Get()) }, func(reading bool) {
		if reading {
			markRead(a.selectedRoom.GetUntracked(), a.threadRoot.GetUntracked(), timeline.GetUntracked().Source.Raw)
		}
	})

	type threadContent struct {
		session, rev uint64
		ignored      config.IgnoredMessageMode
		hideDeleted  bool
	}
	core.Watch(cx, func() threadContent {
		t := thread.Get()
		return threadContent{session: t.session, rev: t.rev, ignored: a.chatIgnoredMessagesMode(), hideDeleted: a.chatHidesDeletedMessages()}
	}, func(c threadContent) {
		rid, root := a.selectedRoom.GetUntracked(), a.threadRoot.GetUntracked()
		prev := timeline.GetUntracked()
		msgs := readThreads(a, func(st *state.Store) []*state.Message {
			if tt := st.ThreadTimelines[rid][root]; tt != nil {
				return snapshotMessagesLocked(tt.Messages, prev)
			}
			return nil
		})
		fresh := c.session != lastSession
		lastSession = c.session
		if fresh {
			lastRead = ""
			nearBottom.Set(true)
		}
		src := chatTimelineSource{
			RoomID: rid, ThreadRootID: root, Raw: msgs,
			IgnoredMode: c.ignored, HideDeletedMessages: c.hideDeleted,
		}
		if !fresh {
			src.ExpandedGroups = prev.Source.ExpandedGroups
		}
		timeline.Set(buildChatTimelineModel(src))
		// Position a new thread once. The list owns subsequent end-following.
		if fresh && len(msgs) > 0 && motion.GetUntracked() == 0 {
			scrollRef.ScrollToEnd(false)
		}
		markRead(rid, root, msgs)
	})

	loadOlder := func() {
		if t := thread.GetUntracked(); !t.hasOlder || t.loadingOlder || a.matrix == nil {
			return
		}
		rid := a.selectedRoom.GetUntracked()
		go a.matrix.PaginateThreadOlder(context.Background(), rid, a.threadRoot.GetUntracked())
	}

	onSent := func(rid id.RoomID) {
		if rid != a.selectedRoom.GetUntracked() || motion.GetUntracked() != 0 {
			return
		}
		nearBottom.Set(true)
		scrollRef.ScrollToEnd(!core.Untracked(cx, cx.Env().ReduceMotion))
	}
	sendCurrent := func(formatted bool) { a.sendComposer(cx, a.threadComposer, formatted, onSent) }
	sendBlocked := core.NewMemo(cx, a.isSelectedRoomSendBlocked)
	currentRoom := func() state.Room {
		return readRoom(a, a.selectedRoom.Get(), func(r *state.Room) state.Room { return *r })
	}

	threadColRef := new(core.Ref)
	return core.View{
		Ref: threadColRef,
		OnMouseDown: func(e core.MouseButtonEvent) {
			if !a.backMouseButton(cx, e) {
				a.activate()
				a.noteInput()
			}
		},
		OnTouch: func(e core.TouchEvent) {
			if e.Phase == core.TouchStart {
				a.activate()
			}
		},
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Column},
		Children: []core.Node{
			core.View{
				StyleFunc: a.threadComposer.timelineStyle,
				Children: []core.Node{
					core.List{
						TestID:        "thread-timeline-scroll",
						Behavior:      timelineScrollBehavior(cx),
						Ref:           scrollRef,
						EstimatedSize: kit.Pt(cx, 56),
						MaxCells:      chatSpareCells,
						Count:         func() int { return timeline.Get().Len() },
						Key:           func(i int) any { return rowAt(i).Key },
						RowType:       func(i int) any { return chatRowPoolType(rowAt(i)) },
						Row: func(cx *core.Scope, row core.ListRow) core.Node {
							return a.threadListCell(cx, row, rowAt, threadViewportW, highlighter, toggleGroup)
						},
						StyleFunc: func() core.Style {
							return core.Style{
								FlexGrow:   1,
								FlexShrink: core.Shrink(1),
								FlexBasis:  core.Pt(0),
								MinHeight:  core.Pt(0),
								Padding:    core.Edges{Top: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 8)},
								FontFamily: a.effectiveChatFontFamily(),
							}
						},
						Header: core.Show{
							When: func() bool { return thread.Get().loadingOlder },
							Then: func(cx *core.Scope) core.Node {
								return core.View{
									Style:    core.Style{AlignItems: core.AlignCenter, Padding: kit.EdgesXY(0, kit.Pt(cx, 8))},
									Children: []core.Node{nsui.Spinner{Size: kit.Pt(cx, 16), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().TextMuted }}},
								}
							},
						},
						// Keep the bottom through font and media remeasurement only while reading the end.
						MaintainVisibleContentPosition: &core.VisibleContentPosition{AutoscrollToBottomThreshold: bottomThreshold},
						AnimateFollowEnd:               true,
						FollowEnd:                      func() bool { return !motionHeld() },
						OnScrollDragStart:              func(core.ScrollEvent) { a.activate(); motion.Set(motion.GetUntracked() | motionDragging) },
						OnScrollDragEnd:                func(core.ScrollEvent) { motion.Set(motion.GetUntracked() &^ motionDragging) },
						OnMomentumStart:                func(core.ScrollEvent) { motion.Set(motion.GetUntracked() | motionMomentum) },
						OnMomentumEnd:                  func(core.ScrollEvent) { motion.Set(motion.GetUntracked() &^ motionMomentum) },
						OnScrollEnd:                    func(core.ScrollEvent) { motion.Set(motion.GetUntracked() &^ motionMomentum) },
						OnScroll: func(ev core.ScrollEvent) {
							nearBottom.Set(ev.ContentSize.Height-ev.Offset.Y-ev.Size.Height < bottomThreshold)
							markRead(a.selectedRoom.GetUntracked(), a.threadRoot.GetUntracked(), timeline.GetUntracked().Source.Raw)
							if ev.Offset.Y < kit.Pt(cx, 200) {
								loadOlder()
							}
						},
					},
					a.floatingLoadingOverlay(cx, loadingOverlaySpec{
						When: func() bool {
							return a.threadRoot.Get() != "" && thread.Get().session == 0 && timeline.Get().Len() == 0
						},
						Label:  func() string { return locales.ChatJumpingToDate(cx) },
						TestID: "thread-loading",
					}),
				},
			},
			a.chatComposer(cx, a.threadComposer, composerLayout{
				column:      threadColRef,
				motionHeld:  motionHeld,
				hidden:      sendBlocked.Get,
				replacement: core.Show{When: sendBlocked.Get, Then: a.sendBlockedBanner("thread-send-blocked-banner")},
			}, currentRoom, func() bool { return a.composerCanSend(a.threadComposer) }, sendCurrent, onSent),
		},
	}
}

func (a *App) threadListCell(
	cx *core.Scope,
	row core.ListRow,
	rowAt func(int) chatRow,
	viewportW *core.Signal[core.Points],
	highlighter textview.Highlighter,
	toggleGroup func(id.EventID),
) core.Node {
	snap := core.NewMemoFunc(cx, func() chatRowSnapshot {
		return snapshotChatRow(rowAt(row.Index()))
	}, chatRowSnapshotEqual)
	slot := &chatRowSlot{memo: snap, inThread: true, viewportW: viewportW, toggleGroup: toggleGroup}
	if initial := slot.getUntracked(); initial.Kind != chatRowMessage || initial.Compact {
		return a.messageRow(cx, slot, highlighter, nil)
	}

	head := core.NewMemo(cx, func() chatHeadSnapshot { return snapshotChatHead(rowAt(row.Index())) })
	_, padTop := a.messageRowHeadSpacing()
	bodyY := core.NewSignal(cx, padTop)
	avatarTop := func() core.Points {
		marginTop, _ := a.messageRowHeadSpacing()
		return marginTop + bodyY.Get() + kit.Pt(cx, messageAvatarMarginTop)
	}
	leftInset := func() core.Points {
		left, _ := chatTimelinePad(kit.Scale(cx), viewportW.Get())
		return left
	}
	return core.View{
		Style: core.Style{Width: core.Pct(100), FlexShrink: core.NoShrink, Position: core.Relative},
		Children: []core.Node{
			a.messageRow(cx, slot, highlighter, func(y core.Points) { bodyY.Set(y) }),
			a.messageGroupAvatarGutter(cx, avatarTop, leftInset, false, head.Get),
		},
	}
}
