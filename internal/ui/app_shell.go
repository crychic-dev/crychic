// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
	"crychic/internal/uiprof"
)

type windowWidth interface {
	Get() float32
	GetUntracked() float32
}

const appTitle = "Crychic"

func loggedInAndVerified(st *state.Store) bool {
	return st.Account.LoggedIn && st.Account.Verified
}

// windowTitle names the app, followed by the room the window shows if any.
func (a *App) windowTitle() string {
	a = a.activeConversation()
	roomID := a.selectedRoom.Get()
	if a.isSinglePane() && a.activePane.Get() != paneChat {
		return appTitle
	}
	title := appTitle
	withAccountStore(a, func(st *state.Store) {
		if !loggedInAndVerified(st) {
			return
		}
		a.observeInvites()
		if inv, ok := st.Invites[a.selectedInvite.Get()]; ok {
			title = appTitle + " - " + inv.Name
			return
		}
		a.observeRoomList()
		if p := a.previewFor(roomID); p != nil {
			title = appTitle + " - " + p.details.Get().Name
		} else if r := st.TimelineRoomLocked(roomID); r != nil && r.Name != "" {
			title = appTitle + " - " + r.Name
		}
	})
	return title
}

// spaceDisplayName returns the localized label for virtual spaces and the raw
// Matrix room name for real spaces.
func (a *App) spaceDisplayName(cx *core.Scope, sp state.Space) string {
	switch sp.Kind {
	case state.SpaceHome:
		return locales.SpaceHome(cx)
	case state.SpaceDMs:
		return locales.SpaceDMs(cx)
	default:
		return sp.Name
	}
}

func (a *App) selectSpace(spaceID id.RoomID) {
	prevSpace := a.selectedSpace.Get()
	a.prof.Record(uiprof.ActorUser, "user.select_space", string(a.selectedRoom.Get()), map[string]any{
		"from_space": string(prevSpace),
		"to_space":   string(spaceID),
	})
	a.selectedInvite.Set("")
	a.selectedSpace.Set(spaceID)
	if a.matrix != nil {
		a.matrix.SetActiveSpace(spaceID)
	}
	a.saveAccountPrefs(func(p *config.AccountPreferences) {
		p.LastSpace = string(spaceID)
	})
	if a.isSinglePane() {
		a.activePane.Set(paneRooms)
	}
}

// spaceReorderTimeout bounds one rail reorder, which may write several
// spaces' orders.
const spaceReorderTimeout = 30 * time.Second

// reorderTopLevelSpace moves a top-level space to toIndex among the rail's
// Matrix spaces.
func (a *App) reorderTopLevelSpace(spaceID id.RoomID, toIndex int) {
	a.reorderTopLevelSpaceThen(spaceID, toIndex, nil)
}

// reorderTopLevelSpaceThen runs done on the UI thread once the move settles,
// so a drag can hold its order until the store has caught up.
func (a *App) reorderTopLevelSpaceThen(spaceID id.RoomID, toIndex int, done func()) {
	failed := func(err error) {
		a.postToRoot(func(rootCx *core.Scope) {
			a.showErrorToast(err, locales.SpaceReorderFailed(rootCx, format.MatrixError(locales.For(rootCx), err)))
		})
	}
	if fn := a.reorderTopLevelSpaceFn; fn != nil {
		err := fn(context.Background(), spaceID, toIndex)
		if done != nil {
			done()
		}
		if err != nil {
			failed(err)
		}
		return
	}
	if a.matrix == nil {
		if done != nil {
			done()
		}
		return
	}
	m := a.matrix
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), spaceReorderTimeout)
		defer cancel()
		err := m.ReorderTopLevelSpace(ctx, spaceID, toIndex)
		a.postToRoot(func(*core.Scope) {
			if done != nil {
				done()
			}
		})
		if err != nil {
			failed(err)
		}
	}()
}

func (a *App) isLeftRoom(roomID id.RoomID) bool {
	if roomID == "" || a.store == nil {
		return false
	}
	return a.store.IsLeftRoom(roomID)
}

func (a *App) isSelectedRoomLeft() bool {
	a.observeInvites() // Left rooms share the invites revision.
	if a.selectedRoom == nil {
		return false
	}
	return a.isLeftRoom(a.selectedRoom.Get())
}

func (a *App) leftRoomCopy(roomID id.RoomID) (state.LeftRoom, bool) {
	if roomID == "" {
		return state.LeftRoom{}, false
	}
	var out state.LeftRoom
	var ok bool
	withInvitesStore(a, func(st *state.Store) {
		if lr := st.LeftRooms[roomID]; lr != nil {
			out = *lr
			ok = true
		}
	})
	return out, ok
}

// cleanupForgottenRoomUI clears UI state for a room that was forgotten or purged.
func (a *App) cleanupForgottenRoomUI(rid id.RoomID) {
	if rid == "" {
		return
	}
	if a.selectedSpace != nil && a.selectedSpace.GetUntracked() == rid {
		a.selectSpace(state.SpaceIDHome)
	}
	if a.roomOpen.targetUntracked() == rid {
		a.cancelOpenRoom()
	}
	if p := a.splitPane(); p != nil && p.selectedRoom.GetUntracked() == rid {
		defer a.closeSplitChat()
	}
	if a.selectedRoom != nil && a.selectedRoom.GetUntracked() == rid {
		a.deselectRoom()
	}
	key := a.roomOpKey(rid)
	a.dropRoomDrafts(key)
	a.galleryModes.DeleteFunc(func(t accountTarget) bool { return t.accountID == key.accountID && t.Room == rid })
	a.dismissedPins.Set(key, "")
	a.invalidateRoomTranslations(rid)
	a.invalidateRoomTranscriptions(rid)
	if a.detailsRoom != nil && a.detailsRoom.GetUntracked() == rid {
		a.detailsRoom.Set("")
	}
	if cur, ok := modalPayload[id.RoomID](a, "leave-room"); ok && cur == rid {
		a.dismissModal("leave-room")
	}
	if cur, ok := modalPayload[id.RoomID](a, "forget-room"); ok && cur == rid {
		a.dismissModal("forget-room")
	}
}

// deselectRoom leaves the open room, keeping its draft, so the main pane is
// blank and a single pane shows the room list.
func (a *App) deselectRoom() {
	a.cancelOpenRoom()
	prev := a.selectedRoom.Get()
	if prev == "" {
		return
	}
	a.prof.Record(uiprof.ActorUser, "user.deselect_room", string(prev), nil)
	a.closeThread()
	a.composer.release()
	a.chatView.SnapshotAndLeaveRoom(prev, "")
	a.selectedRoom.Set("")
	if a.isSinglePane() {
		a.activePane.Set(paneRooms)
	}
	a.setPreview(nil)
	a.composer.restoreDraft(composerDraft{})
	if a.rightPopup != nil && a.rightPopup.Get() != "" {
		a.rightPopup.Set("")
	}
}

func (a *App) selectRoom(roomID id.RoomID) {
	if a.detachedChat() && roomID != a.selectedRoom.GetUntracked() {
		a.openRoom(roomID)
		return
	}
	a.showRoom(roomID, nil)
}

func (a *App) showRoom(roomID id.RoomID, preview *roomPreview) {
	if roomID == "" {
		return
	}
	a.cancelOpenRoom()
	if a.splitPane() != nil {
		a.activate()
	}
	a.selectedInvite.Set("")
	if preview == nil {
		a.closeRoomNotification(roomID)
	}
	prev := a.selectedRoom.Get()
	a.prof.Record(uiprof.ActorUser, "user.select_room", string(roomID), map[string]any{
		"from_room": string(prev),
		"to_room":   string(roomID),
	})
	if prev == roomID && a.previewFor(prev) == preview {
		if a.isSinglePane() {
			a.activePane.Set(paneChat)
		}
		return
	}
	a.closeThread()
	a.composer.release()
	a.chatView.SnapshotAndLeaveRoom(prev, roomID)

	left := a.isLeftRoom(roomID)
	var nextDraft composerDraft
	if !left && preview == nil {
		nextDraft = a.composerDraft(composerTarget{Room: roomID})
	} else if a.rightPane != nil {
		if p := a.rightPane.GetUntracked(); p == emojiRightPane || p == "thread" || p == "threads" {
			a.rightPane.Set("")
		}
	}

	applySignals := func() {
		a.setPreview(preview)
		a.selectedRoom.Set(roomID)
		a.composer.restoreDraft(nextDraft)
		if a.rightPopup != nil && a.rightPopup.GetUntracked() != "" {
			a.rightPopup.Set("")
		}
		if a.isSinglePane() {
			a.activePane.Set(paneChat)
		}
		if preview == nil && !left && a.chatView.isChatFocused(nil, roomID) {
			if svc := a.localMatrix(); svc != nil {
				svc.MarkRoomEnteredRead(context.Background(), roomID, a.paneID)
			}
		}
	}
	if cx := a.chatRootScope(); cx != nil {
		cx.Batch(applySignals)
	} else {
		applySignals()
	}

	if a.matrix != nil && preview == nil {
		go a.matrix.EnsureRoomLoaded(context.Background(), roomID)
	}
}

// dismissKeyboardOnNav hides the software keyboard whenever the user navigates
// to a different pane, room, thread, invite, or toggles message selection.
func (a *App) dismissKeyboardOnNav(cx *core.Scope) {
	type navKey struct {
		pane      singlePane
		room      id.RoomID
		thread    id.EventID
		invite    id.RoomID
		selecting bool
	}
	read := func() navKey {
		var k navKey
		if a.activePane != nil {
			k.pane = a.activePane.Get()
		}
		if a.selectedRoom != nil {
			k.room = a.selectedRoom.Get()
		}
		if a.threadRoot != nil {
			k.thread = a.threadRoot.Get()
		}
		if a.selectedInvite != nil {
			k.invite = a.selectedInvite.Get()
		}
		k.selecting = a.hasSelectedMessages()
		return k
	}
	prev := core.Untracked(cx, read)
	cx.Effect(func() {
		cur := read()
		if cur == prev {
			return
		}
		prev = cur
		if core.Untracked(cx, cx.Env().KeyboardHeight) > 0 {
			cx.DismissKeyboard()
		}
	})
}

// workspaceShown reports whether the root shows a signed-in account's
// workspace rather than startup, sign-in or unlock.
func (a *App) workspaceShown() bool {
	if a.startupState.Get() != "ready" || a.onlyLockedAccounts() {
		return false
	}
	return readAccount(a, loggedInAndVerified)
}

func (a *App) rootDialogs(cx *core.Scope) core.Node {
	bindLazyRootModal(a, cx, "login-proxy", a.loginProxyOpen.Get, a.loginProxyDialog)
	bindLazyRootModal(a, cx, "downloads", a.downloadsOpen.Get, a.downloadsDialog)
	bindLazyRootModal(a, cx, "update-details", a.update.detailOpen.Get, a.updateDetailsDialog)
	bindLazyRootModal(a, cx, "verification", a.verificationDialogOpen, a.verificationDialog)
	bindLazyRootModal(a, cx, "call-switch", a.callSwitchOpen, a.callSwitchDialog)
	return a.rootModalHost.Node(cx)
}

func (a *App) rootContent(cx *core.Scope) core.Node {
	cx.SetScrollbars(appScrollbarMaker(cx, 0))
	return core.Show{
		When: func() bool { return a.startupState.Get() == startupDowngrade },
		Then: func(cx *core.Scope) core.Node {
			return renderDowngradeView(cx, a.roles, a.startupDowngrade, cx.Quit)
		},
		Else: func(cx *core.Scope) core.Node {
			return core.Group{
				core.Show{
					When: a.workspaceShown,
					Then: func(cx *core.Scope) core.Node {
						return a.pushPopOverlay(
							cx,
							func() bool { return a.addingAccount != nil && a.addingAccount.Get() },
							core.Dynamic(func(cx *core.Scope) core.Node {
								_ = a.activeAccountID.Get()
								return a.workspaceView(cx)
							}),
							a.loginView,
							pushPopBack{
								onBack:  func() { a.cancelAddAccount(nil) },
								canBack: func() bool { return cx.Env().KeyboardHeight() == 0 },
							},
						)
					},
					Else: func(cx *core.Scope) core.Node {
						return core.Show{
							When: func() bool { return a.startupState.Get() == "ready" },
							Then: func(cx *core.Scope) core.Node {
								return core.Show{
									When: a.onlyLockedAccounts,
									Then: func(cx *core.Scope) core.Node {
										return core.View{
											Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0), PaddingEnv: core.EnvAll(core.EnvSafeArea)},
											Children: []core.Node{a.lockedAccountsView(cx)},
										}
									},
									Else: a.loginView,
								}
							},
							Else: func(cx *core.Scope) core.Node {
								return core.Show{
									When: func() bool { return a.startupState.Get() != startupPending },
									Then: a.startupView,
								}
							},
						}
					},
				},
				a.workspaceBarBack(cx),
				core.Dynamic(func(cx *core.Scope) core.Node {
					_ = a.modalRev.Get()
					return core.Untracked(cx, func() core.Node { return a.accountDialogs(cx) })
				}),
				a.rootDialogs(cx),
				a.messageExportOverlay(cx),
				a.toastOverlay(cx),
				a.incomingCallOverlay(cx),
				a.diagnosticBanner(cx),
				a.simulationBanner(cx),
			}
		},
	}
}

const (
	spaceRailWidth       core.Points = 60
	defaultLeftRoomWidth core.Points = 256
	minLeftRoomWidth     core.Points = 180
	maxLeftRoomWidth     core.Points = 420
	defaultRightSidebarW core.Points = 318
	minRightSidebarW     core.Points = 240
	maxRightSidebarW     core.Points = 520
	minChatPaneWidth     core.Points = 320
)

// rightSidebarOpen reports whether the inline right sidebar is visible (full
// layout mode). Its pane kind stays stored while no room is open so reopening
// a room restores it.
func (a *App) rightSidebarOpen() bool {
	if a.rightPane == nil || a.rightPane.Get() == "" || !a.allowsRightPane() {
		return false
	}
	if a.selectedRoom == nil || a.selectedRoom.Get() == "" || a.isSelectedRoomPreview() {
		return false
	}
	return a.selectedInvite == nil || a.selectedInvite.Get() == ""
}

// leftPaneRight is what the left pane keeps clear of on its right: the
// window's edge once the pane fills the window, nothing beside the
// conversation.
func (a *App) leftPaneRight() core.EnvInset {
	if a.isSinglePane() {
		return core.EnvSafeArea
	}
	return core.EnvNone
}

func (a *App) sidebarBudget() core.Points {
	if a.dualChat() {
		// Reserve both conversations and the resize handles before clamping either sidebar.
		w := a.geometry().first.Size.Width - a.uiPt(minChatPaneWidth) - 1
		if a.rightSidebarOpen() {
			w--
		}
		return w
	}
	return core.Points(a.logicalWidth())
}

func (a *App) clampedLeftRoomWidth() core.Points {
	w := a.uiPt(defaultLeftRoomWidth)
	if a.leftRoomWidth != nil {
		w = a.uiPt(a.leftRoomWidth.Get())
	}
	if avail := a.sidebarBudget(); avail > 0 {
		reserve := a.uiPt(spaceRailWidth) + a.uiPt(minChatPaneWidth)
		if a.rightSidebarOpen() {
			reserve += a.preferredRightSidebarWidth()
		}
		w = min(w, avail-reserve)
	}
	return max(a.uiPt(minLeftRoomWidth), min(w, a.uiPt(maxLeftRoomWidth)))
}

func (a *App) preferredRightSidebarWidth() core.Points {
	w := defaultRightSidebarW
	if a.rightSidebarWidth != nil {
		w = a.rightSidebarWidth.Get()
	}
	return a.uiPt(max(minRightSidebarW, min(w, maxRightSidebarW)))
}

func (a *App) clampedRightSidebarWidth() core.Points {
	w := a.preferredRightSidebarWidth()
	if avail := a.sidebarBudget(); avail > 0 {
		// Once the room list reaches its minimum, the right sidebar takes
		// the remaining reduction so the conversation still fits.
		reserve := a.uiPt(spaceRailWidth) + a.clampedLeftRoomWidth() + a.uiPt(minChatPaneWidth)
		w = min(w, avail-reserve)
	}
	return max(a.uiPt(minRightSidebarW), w)
}

func (a *App) resizeHandleState(state *core.Signal[base.ResizeHandleState]) func(base.ResizeHandleState) {
	return func(next base.ResizeHandleState) {
		if next == base.HandleDragging || state.GetUntracked() == base.HandleDragging {
			a.resizingPane = next == base.HandleDragging
		}
		state.Set(next)
	}
}

func (a *App) sidebarResizeHandle(
	cx *core.Scope,
	label string,
	getStart func() core.Points,
	onResize func(start, delta core.Points, commit bool),
	onReset func(),
) core.Node {
	var start core.Points
	hovered := core.NewSignal(cx, base.HandleIdle)
	return base.ResizeHandle{
		Label:         label,
		Thickness:     kit.Pt(cx, 6),
		OnStateChange: a.resizeHandleState(hovered),
		OnDragStart:   func() { start = getStart() },
		OnDragMove:    func(d core.Points) { onResize(start, d, false) },
		OnDragEnd:     func(d core.Points) { onResize(start, d, true) },
		OnDoublePress: onReset,
		StyleFunc: func() core.Style {
			p := a.roles()
			w := core.Points(1)
			bg := p.Hairline
			if st := hovered.Get(); st == base.HandleHovered || st == base.HandleDragging {
				w = kit.Pt(cx, 2)
				bg = p.FillStronger
			}
			return core.Style{
				Width:      core.Pt(w),
				Height:     core.Pct(100),
				Background: bg,
			}
		},
	}
}

// Only the view named by the current action may preview the gesture.
type workspacePreview uint8

const (
	previewPane workspacePreview = iota + 1
	previewUserDeck
	previewEmoji
	previewThreadEmoji
	previewSelection
	previewThread
)

func (a *App) resolveBack(cx *core.Scope) backAction {
	if cx.Env().KeyboardHeight() > 0 {
		return backAction{run: cx.DismissKeyboard}
	}
	if a.addingAccount != nil && a.addingAccount.GetUntracked() {
		return backAction{}
	}
	shell := a
	a = a.activeConversation()
	if a.chatView.IsJumpLoading() {
		return backAction{run: func() { a.chatView.CancelJump() }}
	}
	if shell.isUserDeckOpen() {
		return backAction{run: shell.closeUserDeck, preview: previewUserDeck}
	}
	// Changing spaces or leaving an invite can retain a room behind the list.
	if a.isSinglePane() && a.activePane.GetUntracked() == paneRooms {
		return backAction{}
	}
	if cs := a.threadComposer; cs != nil && cs.emojiPanel.open.GetUntracked() {
		return backAction{run: cs.emojiPanel.close, preview: previewThreadEmoji}
	}
	if cs := a.composer; cs != nil && cs.emojiPanel.open.GetUntracked() {
		return backAction{run: cs.emojiPanel.close, preview: previewEmoji}
	}
	if a.hasSelectedMessagesUntracked() {
		return backAction{run: a.clearMessageSelection, preview: previewSelection}
	}
	if a.activeCall != nil && a.selectedRoom != nil && a.callStageExpandedInRoom(a.selectedRoom.GetUntracked()) {
		return backAction{run: func() { a.callStage.Set(callStageDocked) }}
	}
	if a.invitePreviewOpen() {
		return backAction{preview: previewPane, run: a.closeInvitePreview}
	}
	if cs := a.threadComposer; cs != nil && cs.expanded.GetUntracked() {
		return backAction{run: cs.collapse}
	}
	if a.threadPageOpen() {
		return backAction{run: a.closeThread, preview: previewThread}
	}
	if cs := a.composer; cs != nil && cs.expanded.GetUntracked() {
		return backAction{run: cs.collapse}
	}
	if a.chatView != nil && a.chatView.CanJumpBack() {
		return backAction{run: func() { a.chatView.JumpBack() }}
	}
	if a.detachedChat() {
		if a.rightPane.GetUntracked() == "thread" {
			return backAction{run: a.closeThread}
		}
		if a.rightPane.GetUntracked() != "" {
			return backAction{run: func() { a.rightPane.Set("") }}
		}
		return backAction{}
	}
	if a.selectedRoom != nil && a.selectedRoom.GetUntracked() != "" {
		return backAction{preview: previewPane, run: func() { a.leaveChat() }}
	}
	return backAction{}
}

func (a *App) canHandleBack(cx *core.Scope) bool { return a.resolveBack(cx).run != nil }

func (a *App) handleBack(cx *core.Scope) bool { return a.resolveBack(cx).take() }

func (a *App) workspaceView(cx *core.Scope) core.Node {
	cx.OnBackPressWith(func() bool { return a.handleBack(cx) }, core.BackOptions{
		Takes: func() bool { return a.canHandleBack(cx) },
	})
	// Clear the open room only when leaving the workspace on logout, not when
	// switching between signed-in accounts or opening the add-account view.
	cx.Cleanup(func() {
		if a.addingAccount != nil && a.addingAccount.GetUntracked() {
			return
		}
		if !readAccount(a, loggedInAndVerified) {
			a.deselectRoom()
			a.selectedInvite.Set("")
		}
	})
	// The panes reach the window's edges, so their colors run on under the
	// status bar, a display cutout and the home indicator. Each keeps its own
	// content clear of them. Both panes live in core.Holders so resizing across
	// the single-pane breakpoint preserves scroll position, drafts, and focus.
	stage := core.NewHolder(cx, a.roomCallStage)
	workspaceStage.Provide(cx, stage)
	insets := core.InsetsFunc(cx)
	roomList := new(core.Ref)
	leftShellHolder := core.NewHolder(cx, func(cx *core.Scope) core.Node {
		if a.detachedChat() {
			return nil
		}
		core.ProvideInsets(cx, func() core.Edges {
			if a.geometry().posture != flat {
				return core.Edges{}
			}
			return insets()
		})
		leftShellRef := new(core.Ref)
		animateLayoutOnToggle(cx, leftShellRef, a.isSpaceRailCollapsed, func() struct{} { return struct{}{} }, motionPaneLayoutAnim)
		return core.View{
			Ref: leftShellRef,
			StyleFunc: func() core.Style {
				st := core.Style{
					Direction:  core.Column,
					Background: a.sidebarBackground(cx),
				}
				if a.isSinglePane() || a.geometry().posture != flat {
					st.FlexGrow = 1
					st.Width = core.Pct(100)
				} else {
					st.Width = core.Pt(core.Insets(cx).Left + kit.Pt(cx, spaceRailWidth) + a.clampedLeftRoomWidth())
					st.FlexShrink = core.NoShrink
				}
				return st
			},
			Children: []core.Node{
				core.View{
					Ref: roomList,
					Style: core.Style{
						FlexGrow:  1,
						Direction: core.Row,
						MinHeight: core.Pt(0),
						Position:  core.Relative,
					},
					Children: []core.Node{
						core.View{
							TestID:    "space-rail-container",
							InertFunc: a.isSpaceRailCollapsed,
							StyleFunc: func() core.Style {
								collapsed := a.isSpaceRailCollapsed()
								w := kit.Pt(cx, spaceRailWidth)
								op := core.Alpha(1)
								if collapsed {
									w = 0
									op = core.Alpha(0)
								}
								return core.Style{
									Direction: core.Row,
									// Collapsed, it still keeps the room list
									// clear of a display cutout.
									Width:      core.Pt(core.Insets(cx).Left + w),
									FlexShrink: core.NoShrink,
									Height:     core.Pct(100),
									Overflow:   core.Hidden,
									Opacity:    op,
									Transition: core.Transition{
										Duration:   kit.MotionPane,
										Easing:     kit.SnappyCurve,
										Properties: core.TransitionLayout | core.TransitionOpacity,
									},
								}
							},
							Children: []core.Node{a.spaceRail(cx)},
						},
						a.roomSidebar(cx),
						a.userDeckScrim(cx),
					},
				},
				core.View{
					StyleFunc: func() core.Style {
						return core.Style{
							FlexShrink: core.NoShrink,
							PaddingEnv: core.EnvEdges{Left: core.EnvSafeArea, Right: a.leftPaneRight()},
						}
					},
					Children: []core.Node{a.audioBar(cx, leftShellRef), a.callBar(cx, leftShellRef)},
				},
				a.userBar(cx),
				a.userDeckPanel(cx, leftShellRef),
			},
		}
	})
	mainPaneHolder := core.NewHolder(cx, func(cx *core.Scope) core.Node {
		return a.catchBoundary("main pane", nil, a.mainPane)
	})
	secondary := core.NewHolder(cx, a.splitContent)
	conversation := a.conversations(cx, mainPaneHolder, secondary)

	leftHandle := a.sidebarResizeHandle(
		cx,
		locales.AppResizeRoomSidebar(cx),
		func() core.Points { return a.clampedLeftRoomWidth() },
		func(start, delta core.Points, commit bool) {
			next := start + delta
			if next < kit.Pt(cx, minLeftRoomWidth) {
				next = kit.Pt(cx, minLeftRoomWidth)
			}
			if next > kit.Pt(cx, maxLeftRoomWidth) {
				next = kit.Pt(cx, maxLeftRoomWidth)
			}
			// The width is kept at 100%, so it follows the interface scale.
			next /= core.Points(kit.Scale(cx))
			a.leftRoomWidth.Set(next)
			if commit {
				a.prefsStore.Save(func(p *config.Preferences) {
					p.LeftSidebarWidth = int(math.Round(float64(next)))
				})
			}
		},
		func() {
			a.leftRoomWidth.Set(defaultLeftRoomWidth)
			a.prefsStore.Save(func(p *config.Preferences) {
				p.LeftSidebarWidth = int(defaultLeftRoomWidth)
			})
		},
	)

	if a.detachedChat() {
		leftHandle = nil
	}
	rightResizing := core.NewSignal(cx, false)
	lastRightPane := core.NewSignal(cx, "members")
	cx.Effect(func() {
		if p := a.rightPane.Get(); p != "" {
			lastRightPane.Set(p)
		}
	})

	rightHandle := a.sidebarResizeHandle(
		cx,
		locales.AppResizeRightSidebar(cx),
		func() core.Points { return a.clampedRightSidebarWidth() },
		func(start, delta core.Points, commit bool) {
			rightResizing.Set(!commit)
			next := start - delta
			if next < kit.Pt(cx, minRightSidebarW) {
				next = kit.Pt(cx, minRightSidebarW)
			}
			if next > kit.Pt(cx, maxRightSidebarW) {
				next = kit.Pt(cx, maxRightSidebarW)
			}
			next /= core.Points(kit.Scale(cx))
			a.rightSidebarWidth.Set(next)
			if commit {
				a.prefsStore.Save(func(p *config.Preferences) {
					p.RightSidebarWidth = int(math.Round(float64(next)))
				})
			}
		},
		func() {
			rightResizing.Set(false)
			a.rightSidebarWidth.Set(defaultRightSidebarW)
			a.prefsStore.Save(func(p *config.Preferences) {
				p.RightSidebarWidth = int(defaultRightSidebarW)
			})
		},
	)

	ordinary := core.Show{
		When: func() bool { return !a.detachedChat() && a.isSinglePane() },
		// Single-pane (mobile / narrow): animated push/pop navigation (no resize handles)
		Then: func(cx *core.Scope) core.Node {
			return a.pushPopStack(
				cx,
				func() bool { return a.activePane.Get() == paneChat },
				leftShellHolder.Place(),
				conversation(core.EnvAll(core.EnvSafeArea)),
				pushPopBack{
					onBack:  func() { a.handleBack(cx) },
					canBack: func() bool { return a.resolveBack(cx).preview == previewPane },
				},
			)
		},
		// Half & Full: adaptive resizable split panes
		Else: func(cx *core.Scope) core.Node {
			rightOpen := a.rightSidebarOpen
			type rightSidebarGuard struct {
				room    id.RoomID
				invite  id.RoomID
				allowed bool
			}
			rightSplitRef := new(core.Ref)
			animateLayoutOnToggle(cx, rightSplitRef, rightOpen, func() rightSidebarGuard {
				var rid, inv id.RoomID
				if a.selectedRoom != nil {
					rid = a.selectedRoom.Get()
				}
				if a.selectedInvite != nil {
					inv = a.selectedInvite.Get()
				}
				return rightSidebarGuard{room: rid, invite: inv, allowed: a.allowsRightPane()}
			}, func() core.LayoutAnimation {
				if rightResizing.GetUntracked() {
					return core.LayoutAnimation{}
				}
				return motionPaneLayoutAnim()
			})
			return core.View{
				Style: core.Style{
					FlexGrow:  1,
					Direction: core.Row,
					Width:     core.Pct(100),
					Height:    core.Pct(100),
				},
				Children: []core.Node{
					leftShellHolder.Place(),
					leftHandle,
					// leftShell stays outside, and rightSplitRef is positioned
					// absolutely inside a flex slot so Ref.AnimateLayout cannot
					// propagate upward into outerRow siblings when leftShell
					// resizes in the same commit.
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Position: core.Relative},
						Children: []core.Node{
							core.View{
								Ref: rightSplitRef,
								Style: core.Style{
									Position:  core.Absolute,
									Top:       core.Pt(0),
									Right:     core.Pt(0),
									Bottom:    core.Pt(0),
									Left:      core.Pt(0),
									Direction: core.Row,
								},
								Children: []core.Node{
									conversation(core.EnvEdges{Top: core.EnvSafeArea, Bottom: core.EnvSafeArea}),
									core.Show{
										When: rightOpen,
										Then: func(cx *core.Scope) core.Node {
											return rightHandle
										},
									},
									core.View{
										InertFunc: func() bool { return !rightOpen() },
										StyleFunc: func() core.Style {
											open := rightOpen()
											w := core.Points(0)
											tx := kit.Pt(cx, core.Points(24))
											op := core.Alpha(0)
											if open {
												w = a.clampedRightSidebarWidth()
												tx = 0
												op = core.Alpha(1)
											}
											var tr core.Transition
											if !rightResizing.Get() {
												tr = core.Transition{
													Duration:   kit.MotionPane,
													Easing:     kit.SnappyCurve,
													Properties: core.TransitionLayout | core.TransitionOpacity | core.TransitionTransform,
												}
											}
											return core.Style{
												// Closed, it still keeps the conversation
												// clear of a display cutout.
												Width:      core.Pt(w + core.Insets(cx).Right),
												FlexShrink: core.NoShrink,
												Height:     core.Pct(100),
												Overflow:   core.Hidden,
												Opacity:    op,
												Transform:  core.Transform{TranslateX: tx},
												Transition: tr,
											}
										},
										Children: []core.Node{
											retainedPresence(rightOpen, kit.MotionPane, func(cx *core.Scope) core.Node {
												return a.rightSidebar(cx, lastRightPane)
											}),
										},
									},
								},
							},
						},
					},
				},
			}
		},
	}
	workspace := core.Show{
		When: func() bool { return a.geometry().posture != flat },
		Then: func(cx *core.Scope) core.Node {
			return a.foldedWorkspace(cx, leftShellHolder, mainPaneHolder, secondary, stage, conversation)
		},
		Else: func(*core.Scope) core.Node { return ordinary },
	}
	if a.detachedChat() {
		return workspace
	}
	return core.Group{workspace, a.callPiP(roomList)}
}

// rightSidebar renders Members, Attachments, Threads, or Emoji inline on wide windows.
func (a *App) rightSidebar(cx *core.Scope, activePane *core.Signal[string]) core.Node {
	paneKind := func() string {
		if p := a.rightPane.Get(); p != "" {
			return p
		}
		return activePane.Get()
	}
	return core.View{
		TestID:    "right-sidebar",
		InertFunc: func() bool { return !cx.Present() },
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pt(a.clampedRightSidebarWidth() + core.Insets(cx).Right),
				FlexShrink: core.NoShrink,
				Height:     core.Pct(100),
				Direction:  core.Column,
				PaddingEnv: core.EnvEdges{Top: core.EnvSafeArea, Right: core.EnvSafeArea, Bottom: core.EnvSafeArea},
				Background: a.sidebarBackground(cx),
			}
		},
		Children: []core.Node{
			// Unified 48pt sidebar header aligned with the chat header
			core.View{
				Desktop: windowDragHandle(cx),
				Style: core.Style{
					Height:         core.Pt(kit.Pt(cx, 48)),
					FlexShrink:     core.NoShrink,
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifySpaceBetween,
					Padding:        core.Edges{Left: kit.Pt(cx, 16), Right: kit.Pt(cx, 8)},
					Borders:        core.Edges{Bottom: 1},
					BorderColor:    theme.ColorHairline,
				},
				Children: []core.Node{
					paneTitle(cx, func() string {
						switch paneKind() {
						case "attachments":
							return locales.AttachTitle(cx)
						case emojiRightPane:
							return locales.ChatEmojisStickers(cx)
						case "thread":
							return locales.ThreadTitle(cx)
						case "threads":
							return locales.ThreadsTitle(cx)
						default:
							return locales.MembersTitle(cx)
						}
					}),
					a.adwCloseButton(cx, func() {
						if paneKind() == "thread" {
							a.closeThread()
							return
						}
						a.rightPane.Set("")
						a.prefsStore.Save(func(p *config.Preferences) {
							p.ShowMembers = false
						})
					}),
				},
			},
			// Active pane content
			core.Dynamic(func(cx *core.Scope) core.Node {
				switch paneKind() {
				case emojiRightPane:
					return core.View{
						Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Column},
						Children: []core.Node{a.emojiPaneBody(cx)},
					}
				case "thread":
					return a.threadPaneBody(cx)
				case "threads":
					return a.threadsPaneBody(cx)
				case "attachments":
					return core.View{
						Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Column},
						Children: a.attachmentsPaneBody(cx, func() core.Points {
							h := (a.clampedRightSidebarWidth() - kit.Pt(cx, 36)) / 3
							if h < kit.Pt(cx, 64) {
								return kit.Pt(cx, 64)
							}
							return h
						}),
					}
				default:
					return core.View{
						Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Column},
						Children: a.memberListChildren(cx, true),
					}
				}
			}),
		},
	}
}

func (a *App) toastOverlay(root *core.Scope) core.Node {
	active := func() bool { return a.toastText.Get() != "" || a.exitReport != nil && a.exitReport.Get() != nil }
	return animatedPresence(root, active, toastMotion(), func(cx *core.Scope, animated *core.AnimatedStyle) core.Node {
		// Latch the last shown content so a dismissing toast fades out
		// with its final text/actions instead of collapsing on frame 0.
		lastTransient := a.toastText.GetUntracked() != ""
		lastText := a.toastText.GetUntracked()
		lastLimit := a.toastLimit.GetUntracked()
		showTransient := func() bool {
			if cx.Present() && active() {
				lastTransient = a.toastText.Get() != ""
			}
			return lastTransient
		}
		shownText := func() string {
			if cx.Present() {
				if t := a.toastText.Get(); t != "" {
					lastText = t
				}
			}
			return lastText
		}
		shownLimit := core.NewMemo(cx, func() mxmodel.UserLimit {
			if cx.Present() && a.toastText.Get() != "" {
				lastLimit = a.toastLimit.Get()
			}
			return lastLimit
		})
		pill := func(pointer core.PointerEvents, padding core.Edges, children []core.Node) core.Node {
			return core.View{
				InertFunc: func() bool { return !cx.Present() },
				Style: core.Style{
					MaxWidth:    core.Pct(100),
					Background:  theme.ColorPopover,
					BorderWidth: 1,
					BorderColor: theme.ColorBorder,
					// Round ends on one line, and corners that clear the text
					// on more.
					CornerRadius:  kit.Pt(cx, 24),
					Padding:       padding,
					Direction:     core.Row,
					AlignItems:    core.AlignCenter,
					Gap:           kit.Pt(cx, 12),
					PointerEvents: pointer,
					Shadows:       []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: theme.ColorShadow}},
					Animated:      animated,
				},
				Children: children,
			}
		}
		return core.Overlay{
			Topmost:       true,
			PointerEvents: core.PointerEventsBoxNone,
			StyleFunc: func() core.Style {
				// An overlay's place is in the whole window, behind the
				// software keyboard too.
				safe := core.Insets(cx)
				return core.Style{
					Bottom:         core.Pt(safe.Bottom + cx.Env().KeyboardHeight() + kit.Pt(cx, 28)),
					Left:           core.Pt(0),
					Width:          core.Pct(100),
					Padding:        core.Edges{Left: safe.Left + kit.Pt(cx, 12), Right: safe.Right + kit.Pt(cx, 12)},
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
				}
			},
			Children: []core.Node{
				core.Show{
					When: showTransient,
					Then: func(cx *core.Scope) core.Node {
						return core.Dynamic(func(cx *core.Scope) core.Node {
							limit := shownLimit.Get()
							children := []core.Node{
								core.Text{
									ContentFunc: shownText,
									Style: core.Style{
										FlexShrink: core.Shrink(1),
										Color:      theme.ColorText,
										FontSize:   kit.Pt(cx, 13),
										FontWeight: core.FontWeightMedium,
									},
								},
							}
							if !mxmodel.IsWebURL(limit.InfoURI) {
								return pill(core.PointerEventsNone, kit.EdgesXY(kit.Pt(cx, 18), kit.Pt(cx, 8)), children)
							}
							children = append(children, a.adwCompactButton(cx, func() string {
								if limit.CanUpgrade {
									return locales.UserLimitUpgrade(cx)
								}
								return locales.UserLimitLearnMore(cx)
							}, adwButtonRegular, func() { cx.OpenURL(limit.InfoURI, nil) }))
							return pill(core.PointerEventsOn, kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 6)), children)
						})
					},
					Else: func(cx *core.Scope) core.Node {
						return pill(core.PointerEventsOn, core.Edges{Left: kit.Pt(cx, 18), Right: kit.Pt(cx, 6), Top: kit.Pt(cx, 6), Bottom: kit.Pt(cx, 6)}, a.exitReportToast(root))
					},
				},
			},
		}
	})
}
