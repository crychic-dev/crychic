// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview/highlight"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// Rate-limit failed attempts without delaying successful pages or adding
// another second after a slow network failure.
func loadChatPage(rid id.RoomID, load func(context.Context, id.RoomID) error, rearm func(id.RoomID)) {
	started := time.Now()
	if err := load(context.Background(), rid); err != nil {
		time.Sleep(time.Second - time.Since(started))
		rearm(rid)
	}
}

// leaveChat leaves the open room for the room list.
func (a *App) leaveChat() bool {
	if a.selectedRoom.Get() == "" {
		return false
	}
	if a.splitPane() != nil {
		if a.isSinglePane() {
			a.activePane.Set(paneRooms)
		} else {
			a.closeSplitChat()
		}
		return true
	}
	a.deselectRoom()
	return true
}

var workspaceStage = core.NewKey[*core.Holder]("workspace stage", nil)

func (p *ChatPane) chatPane(cx *core.Scope, chatPaneRef *core.Ref) core.Node {
	a := p.ui
	// Metadata-only changes (including unread counters) do not invalidate
	// the timeline. Filter other rooms before waking the header or pills.
	currentRoom := core.NewMemoFunc(cx, func() state.Room {
		a.observeActiveTimeline()
		rid := a.selectedRoom.Get()
		if p := a.previewFor(rid); p != nil {
			d := p.details.Get()
			return state.Room{ID: rid, Name: d.Name, Abbr: d.Abbr, ColorIndex: d.ColorIndex, AvatarMXC: d.AvatarMXC, Topic: d.Topic, TopicHTML: d.TopicHTML, IsEncrypted: d.IsEncrypted, CanonicalAlias: d.CanonicalAlias}
		}
		return readTimelineRoom(a, rid, func(r *state.Room) state.Room { return *r })
	}, state.SameRoomSummary).Get
	unread := a.chatUnreadPresentation(cx, currentRoom)

	newMessagesNotify := func() bool {
		return a.unreadBadge(currentRoom()) != unreadBadgeQuiet
	}

	a.chatView.BindSignals(cx)
	a.chatView.SetOnLoadMoreAtStart(func(rid id.RoomID) {
		if p := a.previewFor(rid); p != nil {
			h := p.history.GetUntracked()
			if h.older != "" && h.err == nil {
				a.loadPreviewPage(p)
			}
			return
		}
		if a.matrix == nil {
			return
		}
		var focused bool
		a.store.WithRLock(func(st *state.Store) {
			focused = st.FocusedTimelines[rid][p.paneID] != nil
		})
		load := a.matrix.PaginateOlder
		if focused {
			svc := a.matrix
			load = func(ctx context.Context, rid id.RoomID) error {
				return svc.PaginateFocusedOlder(ctx, rid, p.paneID)
			}
		}
		go loadChatPage(rid, load, a.chatView.RearmLoadMoreAtStart)
	})
	a.chatView.SetOnLoadMoreAtEnd(func(rid id.RoomID) {
		if a.matrix != nil {
			svc := a.matrix
			go loadChatPage(rid, func(ctx context.Context, rid id.RoomID) error {
				return svc.PaginateFocusedNewer(ctx, rid, p.paneID)
			}, a.chatView.RearmLoadMoreAtEnd)
		}
	})
	a.bindChatAutoFollowEffects(cx)

	typingText := func() string {
		names := a.typingNames.Get()
		switch len(names) {
		case 0:
			return ""
		case 1:
			return locales.ChatTypingOne(cx, names[0])
		case 2:
			return locales.ChatTypingTwo(cx, names[0], names[1])
		default:
			return locales.ChatTypingMany(cx)
		}
	}

	enter := a.newRoomEnterMotion(cx)

	return core.View{
		Ref: chatPaneRef,
		Style: core.Style{
			FlexGrow:   1,
			MinWidth:   core.Pt(0),
			Direction:  core.Column,
			Background: theme.ColorView,
		},
		Children: []core.Node{
			a.chatHeaderBar(cx, currentRoom, enter),
			a.compactChatCallBar(cx, chatPaneRef),
			a.compactChatAudioBar(cx, chatPaneRef),
			core.Show{When: func() bool { return a.stagePane() == a && !a.tabletopStage() }, Then: func(cx *core.Scope) core.Node {
				return workspaceStage.Use(cx).Place()
			}},
			core.Show{When: func() bool { return a.tabletopStage() && a.stagePane() == a }, Then: func(cx *core.Scope) core.Node {
				return a.callStageControlBar(cx, func() bool { return false }, nil)
			}},
			a.callStageResizeHandle(cx),
			// Keep chat timeline and composer mounted while the call stage is
			// expanded so scroll position and draft text survive stage toggles.
			core.View{
				Ref: &a.chatView.columnRef,
				StyleFunc: func() core.Style {
					st := core.Style{
						FlexGrow:  1,
						MinHeight: core.Pt(0),
						Direction: core.Column,
					}
					if a.callStageExpandedInRoom(a.selectedRoom.Get()) {
						st.Display = core.DisplayNone
					}
					return st
				},
				Children: []core.Node{
					core.View{StyleFunc: a.composer.timelineStyle, Children: []core.Node{
						a.roomCallBanner(cx),
						a.serverNoticeBanner(cx),
						a.knockRequestsBanner(cx),
						a.pinnedMessageBar(cx),
						a.timelineOrderBanner(cx),
						a.chatTimeline(cx, unread, newMessagesNotify, typingText, enter),
					}},
					a.chatBottomChrome(cx, currentRoom),
				},
			},
		},
	}
}

func (a *App) chatBottomChrome(cx *core.Scope, currentRoom func() state.Room) core.Node {
	sendBlocked := core.NewMemo(cx, a.isSelectedRoomSendBlocked)
	canSend := func() bool { return a.composerCanSend(a.composer) }
	onSent := func(rid id.RoomID) {
		a.chatEndTransition()
		a.chatView.ScrollToBottomAndMarkRead(cx, rid, true)
	}
	sendCurrent := func(formatted bool) { a.sendComposer(cx, a.composer, formatted, onSent) }

	return a.chatComposer(cx, a.composer, composerLayout{
		column:     &a.chatView.columnRef,
		motionHeld: a.chatView.IsMotionHeld,
		hidden:     func() bool { return a.hasSelectedMessages() || a.isSelectedRoomReadOnly() || sendBlocked.Get() },
		replacement: core.Show{
			When: a.hasSelectedMessages,
			Then: a.messageSelectionBar,
			Else: func(*core.Scope) core.Node {
				return core.Group{
					core.Show{When: a.isSelectedRoomLeft, Then: a.leftRoomBanner},
					core.Show{When: a.isSelectedRoomPreview, Then: a.previewRoomBanner},
					core.Show{When: sendBlocked.Get, Then: a.sendBlockedBanner("send-blocked-banner")},
				}
			},
		},
	}, currentRoom, canSend, sendCurrent, onSent)
}

func (a *App) bindChatAutoFollowEffects(cx *core.Scope) {
	cx.Effect(func() {
		a.chatView.SyncFromStore(cx)
	})
	transitioning := false
	core.Watch(cx, func() bool { return a.roomTransitioning != nil && a.roomTransitioning.Get() }, func(on bool) {
		ended := transitioning && !on
		transitioning = on
		if ended {
			a.chatView.onTransitionEnded()
		}
	})

	prevFocused := true
	cx.Effect(func() {
		rid := a.selectedRoom.Get()
		focused := a.chatView.isChatFocused(cx, rid)
		wasFocused := prevFocused
		prevFocused = focused
		if focused && !wasFocused && rid != "" {
			a.chatView.OnFocusRegained(cx, rid)
		}
	})
}

func (a *App) chatHistoryEdge(cx *core.Scope, older bool) core.Node {
	visible := a.chatView.HasEndFooter
	if older {
		visible = func() bool { return !a.chatView.IsEmpty() }
	}
	return core.Show{When: visible, Then: func(edgeCx *core.Scope) core.Node {
		loading := visible
		label := func() string { return locales.ChatLoadingNewer(cx) }
		var retry core.Node
		if older {
			failed := func() bool {
				p := a.previewFor(a.selectedRoom.Get())
				return p != nil && p.history.Get().err != nil
			}
			hasMore := a.chatView.HasMoreOlder
			loading = kit.DelayedIndicator(edgeCx, func() bool {
				if p := a.previewFor(a.selectedRoom.Get()); p != nil {
					return p.history.Get().loading
				}
				return hasMore()
			})
			label = func() string {
				if hasMore() {
					if !loading() {
						return ""
					}
					return locales.ChatLoadingEarlier(cx)
				}
				if failed() {
					return ""
				}
				return locales.ChatNoEarlier(cx)
			}
			retry = core.Show{
				When: failed,
				Then: func(cx *core.Scope) core.Node {
					return kit.CompactButton(cx, func() string { return locales.PreviewHistoryRetryEarlier(cx) }, kit.ButtonRegular, func() {
						if p := a.previewFor(a.selectedRoom.Get()); p != nil {
							a.loadPreviewPage(p)
						}
					})
				},
			}
		}
		return core.View{
			Style: core.Style{
				Width: core.Pct(100), Height: core.Pt(kit.Pt(edgeCx, chatPadTop)), FlexShrink: core.NoShrink,
				Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: kit.Pt(edgeCx, 8),
			},
			Children: []core.Node{
				retry,
				core.Show{When: loading, Then: func(*core.Scope) core.Node {
					return nsui.Spinner{Size: kit.Pt(edgeCx, 14), LineWidth: kit.Pt(edgeCx, 1.8), Tint: func() core.Color { return a.roles().TextMuted }}
				}},
				core.Text{ContentFunc: label, StyleFunc: func() core.Style {
					return core.Style{FontSize: a.chatTextPt(kit.Pt(edgeCx, 12.5)), Color: theme.ColorTextMuted}
				}},
			},
		}
	}}
}

func (a *App) chatTimelineResizePolicy(cx *core.Scope) func() core.ListResizePolicy {
	v := a.chatView
	// A yielding panel still occupies the keyboard's slot during the handoff.
	panelVisible := func(cs *composerState) bool {
		return cs != nil && (cs.emojiPanel.open.Get() || cs.emojiPanel.yielding.Get())
	}
	var inputOpen, openedAtBottom bool
	cx.Effect(func() {
		open := cx.Env().KeyboardHeight() > 0 || panelVisible(a.composer) || panelVisible(a.threadComposer)
		anchor := v.resizeAnchor.GetUntracked()
		if open != inputOpen {
			// Dismissal can reveal the live end even if the reader scrolled up while typing.
			if open {
				openedAtBottom = v.IsFollowingBottom()
			}
			anchor.revealEnd = !open && openedAtBottom && !v.IsFollowingBottom()
			inputOpen = open
		}
		if a.hasComposerTarget() {
			anchor.target = a.chatComposerTargetEvent()
		}
		v.resizeAnchor.Set(anchor)
	})

	return core.NewMemo(cx, func() core.ListResizePolicy {
		// Selection replaces the composer. Keep the reader's offset and start
		// measuring the composer gap again only after the toolbar closes.
		if a.hasSelectedMessages() {
			return core.ListResizePolicy{Anchor: core.ListResizeAuto}
		}
		policy := core.ListResizePolicy{Anchor: core.ListResizeKeepEnd, Within: &v.columnRef}
		anchor := v.resizeAnchor.Get()
		if anchor.target != "" {
			if index := v.modelSig.Get().IndexByEventID(anchor.target); index >= 0 {
				policy.Target = &core.ListResizeTarget{Index: index, Margin: kit.Pt(cx, 8)}
			}
		} else if anchor.revealEnd {
			policy.Anchor = core.ListResizeAuto
		}
		return policy
	}).Get
}

func (a *App) chatTimeline(
	cx *core.Scope,
	unread func() unreadPresentation,
	newMessagesNotify func() bool,
	typingText func() string,
	enter roomEnterMotion,
) core.Node {
	highlighter := highlight.New(cx)
	cx.Effect(func() {
		if a.activeChat.Get() != &a.ChatPane {
			return
		}
		cx.OnKey("alt+left", func() { a.chatView.JumpBack() })
		cx.OnKeyWith("pageup", core.KeyOptions{Repeat: true}, func() { a.chatView.PageScroll(cx, -1) })
		cx.OnKeyWith("pagedown", core.KeyOptions{Repeat: true}, func() { a.chatView.PageScroll(cx, 1) })
	})
	roomDelay := func(owner *core.Scope, condition func() bool) func() bool {
		return kit.DelayedIndicator(owner, func() bool { a.selectedRoom.Get(); return condition() })
	}
	showEmpty := roomDelay(cx, func() bool { return a.chatView.IsEmpty() && !a.chatView.IsLoadingRoom() })
	restoring := func() bool {
		a.selectedRoom.Get()
		if a.chatView.IsLoadingRoom() {
			return true
		}
		// While an empty room is still hydrating before the delayed empty
		// state shows, the timeline background is blank — show the spinner.
		return a.chatView.IsEmpty() && !showEmpty() && !a.isSelectedRoomPreview()
	}
	rowKey := func(i int) any {
		m := a.chatView.modelSig.Get()
		if m == nil || i < 0 || i >= len(m.Rows) {
			return ""
		}
		return m.Rows[i].Key
	}
	return core.View{
		Ref: &a.chatView.boxRef,
		OnMouseDown: func(e core.MouseButtonEvent) {
			if !a.backMouseButton(cx, e) {
				a.activate()
			}
		},
		Style: core.Style{
			FlexGrow:   1,
			FlexShrink: core.Shrink(1),
			FlexBasis:  core.Pt(0),
			MinHeight:  core.Pt(0),
			Position:   core.Relative,
			// Clips the timeline while it rises into place on room switch.
			Overflow: core.Hidden,
		},
		Children: []core.Node{
			core.View{
				Responder: a.timelineSelectionResponder(cx),
				OnTouch:   func(e core.TouchEvent) { a.handleTimelineTouch(cx, e) },
				StyleFunc: func() core.Style {
					return core.Style{
						FlexGrow:   1,
						FlexShrink: core.Shrink(1),
						FlexBasis:  core.Pt(0),
						MinHeight:  core.Pt(0),
						Direction:  core.Column,
						FontFamily: a.effectiveChatFontFamily(),
						Animated:   enter.timelineStyle(),
					}
				},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							st := core.Style{
								FlexGrow:   1,
								FlexShrink: core.Shrink(1),
								FlexBasis:  core.Pt(0),
								MinHeight:  core.Pt(0),
								Direction:  core.Column,
							}
							if a.chatView.IsUnpositioned() {
								st.Opacity = core.Alpha(0)
							}
							return st
						},
						Children: []core.Node{
							core.List{
								TestID:    "chat-timeline-scroll",
								Behavior:  timelineScrollBehavior(cx),
								Ref:       &a.chatView.ref,
								Alignment: core.ListAlignEnd,
								MaintainVisibleContentPosition: &core.VisibleContentPosition{
									AutoscrollToBottomThreshold: chatAtBottomThreshold,
								},
								AnimateFollowEnd:         true,
								FollowEnd:                func() bool { return a.chatView.ShouldFollowEnd() && !a.hasComposerTarget() },
								ResizePolicy:             a.chatTimelineResizePolicy(cx),
								EstimatedSize:            kit.Pt(cx, chatEstimatedRowHeight),
								MaxCells:                 chatSpareCells,
								LoadMoreAtStartThreshold: float32(chatLoadMoreScreens),
								LoadMoreThreshold:        float32(chatLoadMoreScreens),
								StyleFunc: func() core.Style {
									return core.Style{
										FlexGrow:   1,
										FlexShrink: core.Shrink(1),
										FlexBasis:  core.Pt(0),
										MinHeight:  core.Pt(0),
										Padding:    core.Edges{Bottom: kit.Pt(cx, chatPadBottom)},
										Animated:   a.chatView.rowsAnimatedStyle(),
									}
								},
								Count: func() int {
									if a.chatView.modelSig == nil {
										return 0
									}
									return a.chatView.modelSig.Get().Len()
								},
								Key: rowKey,
								RowType: func(i int) any {
									m := a.chatView.modelSig.Get()
									if m == nil || i < 0 || i >= len(m.Rows) {
										return chatRowPool{}
									}
									return chatRowPoolType(m.Rows[i])
								},
								Row: func(_ *core.Scope, r core.ListRow) core.Node {
									return a.catchBoundary("chat row", func() any { return rowKey(r.Index()) }, func(rowCx *core.Scope) core.Node {
										return a.chatListCell(rowCx, r, highlighter)
									})
								},
								StickySpans: func() []core.ListSpan {
									if a.chatView.modelSig == nil {
										return nil
									}
									if m := a.chatView.modelSig.Get(); m != nil {
										return m.AvatarSpans
									}
									return nil
								},
								StickyAccessory: a.chatAvatarAccessory,
								Header:          a.chatHistoryEdge(cx, true),
								Footer:          a.chatHistoryEdge(cx, false),
								Empty: core.Show{
									When: func() bool { return !a.isSelectedRoomPreview() && showEmpty() },
									Then: func(emptyCx *core.Scope) core.Node {
										return kit.StatusPage(emptyCx, lucide.MessageCircle, func() string { return locales.ChatNoMessagesTitle(emptyCx) }, func() string { return locales.ChatNoMessagesDesc(emptyCx) })
									},
								},
								OnLayout: func(b core.Bounds) {
									a.chatView.OnLayout(cx, b)
								},
								OnScroll: func(ev core.ScrollEvent) {
									a.chatView.OnScroll(cx, ev)
								},
								OnViewableItemsChange: a.chatView.OnViewableItemsChange,
								OnLoadMoreAtStart:     a.chatView.OnLoadMoreAtStart,
								OnLoadMore:            a.chatView.OnLoadMoreAtEnd,
								OnScrollDragStart: func(core.ScrollEvent) {
									a.activate()
									a.chatView.OnDragStart(a.selectedRoom.Get())
								},
								OnScrollDragEnd: func(ev core.ScrollEvent) {
									a.chatView.OnDragEnd(a.selectedRoom.Get(), ev)
								},
								OnMomentumStart: func(core.ScrollEvent) { a.chatView.OnMomentumStart() },
								OnMomentumEnd:   func(core.ScrollEvent) { a.chatView.OnMomentumEnd() },
								OnScrollEnd:     func(core.ScrollEvent) { a.chatView.OnScrollEnd() },
							},
						},
					},
				},
			},
			a.chatJumpGhostOverlay(cx, highlighter),
			a.floatingLoadingOverlay(cx, loadingOverlaySpec{
				When:   restoring,
				Label:  func() string { return locales.ChatJumpingToDate(cx) },
				TestID: "chat-restore-loading",
				Delay:  loadingDelayRoom,
			}),
			a.floatingLoadingOverlay(cx, loadingOverlaySpec{
				When:     a.chatView.IsJumpLoading,
				Label:    func() string { return jumpLoadingLabel(cx, a.chatView.JumpLoadingSource()) },
				OnCancel: func() { a.chatView.CancelJump() },
				TestID:   "chat-jump-loading",
			}),
			core.Show{When: func() bool { return a.isSelectedRoomPreview() && a.chatView.IsEmpty() }, Then: func(cx *core.Scope) core.Node {
				return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0)}, Children: []core.Node{a.previewTimelineStatus(cx)}}
			}},
			a.chatTypingStripOverlay(cx, typingText),
			a.chatDayPillView(cx),
			a.chatNewMessagesPill(cx, a.chatView.IsFocused, unread, newMessagesNotify),
		},
	}
}
