// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"crychic/internal/backend"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

// ChatPane owns one conversation surface. ui is the receiver for its room,
// message and modal actions. Only the primary receiver follows account switches;
// siblings share AppCore and the actual window, never its navigation or session.
type ChatPane struct {
	*WindowController
	store            *state.Store
	matrix           backend.Service
	ui               *App
	paneID           string
	session          *backend.Session
	activeAccountID  *core.Signal[string]
	highlightedEvent *core.Signal[id.EventID]
	highlightTimer   *kit.ScopeTimer
	threadNearBottom *core.Signal[bool]
	lastComposer     *composerState
	threadTimeline   *core.Signal[*chatTimelineModel]
	anchors          map[id.RoomID]paneAnchor
	initialRoom      id.RoomID

	roomOpen roomOpenRequest
	// roomTransitioning holds non-urgent work while the single-pane push
	// into the conversation runs.
	roomTransitioning *core.Signal[bool]

	typingNames *core.Signal[[]string]

	previewURLEnabled     *core.Signal[bool]
	mediaRetryGen         *core.Signal[uint64]
	linkPreviewRetryGen   *core.Signal[uint64]
	rev                   *core.Signal[uint64]
	roomListRev           *core.Signal[uint64]
	activeRoomTimelineRev *core.Signal[uint64]
	accountStateRev       *core.Signal[uint64]
	membersRev            *core.Signal[uint64]
	presenceRev           *core.Signal[uint64]
	callsRev              *core.Signal[uint64]
	threadsRev            *core.Signal[uint64]
	invitesRev            *core.Signal[uint64]
	scheduledRev          *core.Signal[uint64]
	serviceRev            *core.Signal[uint64] // state kept by the Matrix service rather than the store
	explicitStateChange   bool
	activePane            *core.Signal[singlePane] // paneRooms or paneChat (used in layoutMobile and layoutNarrow)
	selectedSpace         *core.Signal[id.RoomID]
	selectedRoom          *core.Signal[id.RoomID]
	revealedSpoilers      *keyedValues[spoilerKey, bool]
	revealedText          *keyedValues[textSpoilerKey, bool]
	previewRoom           *core.Signal[*roomPreview]
	selectedInvite        *core.Signal[id.RoomID] // invite shown in place of the selected room
	rightPane             *core.Signal[string]    // inline right sidebar: "", "members", "attachments", "thread", "threads"
	rightPopup            *core.Signal[string]    // explicit narrow-window popup: "", "members", "attachments"
	popupInstantCloseGen  uint64                  // bumped to suppress mobile popup slide-out animation during handoffs
	memberQuery           *core.Signal[string]
	composer              *composerState
	threadComposer        *composerState
	// keyboardHeightPortrait and keyboardHeightLandscape remember the software
	// keyboard's last settled height for each orientation, which the mobile
	// emoji panel matches.
	keyboardHeightPortrait  core.Points
	keyboardHeightLandscape core.Points
	composerFocus           *core.Signal[uint64]     // bumps to focus the main composer input
	threadRoot              *core.Signal[id.EventID] // open thread of the selected room
	selection               messageSelection
	// batchDelete counts the redactions of a running multi-message delete.
	batchDelete       *core.Signal[batchDeleteProgress]
	mentionCursorRoom id.RoomID
	mentionCursorID   id.EventID

	chatView *chatView
}

type paneAnchor struct {
	event  id.EventID
	offset float32
}

func (a *App) bindChatPane(paneID string) {
	a.ui, a.paneID = a, paneID
	a.chatView = newChatView(&a.ChatPane)
}

func (a *App) initChatPane(cx *core.Scope, accountID string, initialSpace, initialRoom id.RoomID) {
	prefs := a.prefsStore.Get()
	a.highlightedEvent = core.NewSignal[id.EventID](cx, "")
	a.threadNearBottom = core.NewSignal(cx, false)
	a.previewURLEnabled = core.NewSignal(cx, a.serverCapabilities().PreviewURLEnabled)
	a.mediaRetryGen = core.NewSignal(cx, uint64(0))
	a.linkPreviewRetryGen = core.NewSignal(cx, uint64(0))
	a.rev = core.NewSignal(cx, uint64(1))
	a.roomListRev = core.NewSignal(cx, uint64(0))
	a.activeRoomTimelineRev = core.NewSignal(cx, uint64(0))
	a.accountStateRev = core.NewSignal(cx, uint64(0))
	a.membersRev = core.NewSignal(cx, uint64(0))
	a.presenceRev = core.NewSignal(cx, uint64(0))
	a.callsRev = core.NewSignal(cx, uint64(0))
	a.threadsRev = core.NewSignal(cx, uint64(0))
	a.invitesRev = core.NewSignal(cx, uint64(0))
	a.scheduledRev = core.NewSignal(cx, uint64(0))
	a.serviceRev = core.NewSignal(cx, uint64(0))
	a.activeAccountID = core.NewSignal(cx, accountID)

	a.activePane = core.NewSignal(cx, paneRooms)
	initialRightPane := ""
	if prefs.ShowMembers && !a.detachedChat() {
		initialRightPane = "members"
	}
	a.selectedSpace = core.NewSignal(cx, initialSpace)
	a.selectedRoom = core.NewSignal(cx, initialRoom)
	a.revealedSpoilers = newKeyedValues[spoilerKey, bool](cx)
	a.revealedText = newKeyedValues[textSpoilerKey, bool](cx)
	cx.Effect(func() {
		_ = a.selectedRoom.Get()
		_ = a.activeAccountID.Get()
		a.revealedSpoilers.items.Replace(nil)
		a.revealedText.items.Replace(nil)
	})
	a.followRoomRevisions(cx)
	a.typingNames = core.NewSignalFunc(cx, []string(nil), slices.Equal)
	cx.Effect(func() {
		// Account reloads can replace the service without changing the room ID.
		_ = a.activeAccountID.Get()
		a.observeService()
		followRoomTyping(cx.Child(), a.store, a.selectedRoom.Get(), a.typingNames)
	})
	a.previewRoom = core.NewSignal[*roomPreview](cx, nil)
	a.roomOpen.init(cx)
	a.roomTransitioning = core.NewSignal(cx, false)
	a.selectedInvite = core.NewSignal[id.RoomID](cx, "")
	a.rightPane = core.NewSignal(cx, initialRightPane)
	a.rightPopup = core.NewSignal(cx, "")
	a.inviteCollapsed = core.NewSignal(cx, false)
	a.memberQuery = core.NewSignal(cx, "")
	a.composer = newComposerState(cx)
	a.composerFocus = core.NewSignal(cx, uint64(0))
	a.threadRoot = core.NewSignal[id.EventID](cx, "")
	a.threadComposer = newComposerState(cx)
	a.threadComposer.thread = a.threadRoot.Get
	a.selection = newMessageSelection(cx)
	a.batchDelete = core.NewSignal(cx, batchDeleteProgress{})
	cx.Effect(func() {
		_ = a.selectedRoom.Get()
		_ = a.previewRoom.Get()
		cx.Untrack(a.clearMessageSelection)
	})
	a.composer.pane, a.threadComposer.pane = &a.ChatPane, &a.ChatPane
}

// mountChatPane binds a sibling to a session, even when its account isn't
// selected in the main window. The caller owns cx and the enclosing layout.
func (a *App) mountChatPane(cx *core.Scope, w *WindowController, paneID string, sess *backend.Session, room id.RoomID) *ChatPane {
	if paneID == "" || paneID == mxmodel.MainPaneID || a.panes[paneID] != nil || sess == nil || sess.Store == nil {
		panic("invalid chat pane binding")
	}
	b := &App{
		AppCore: a.AppCore, appPrefs: a.appPrefs, ChatPane: ChatPane{WindowController: w}, rootCx: cx,
		dirs: a.dirs, prefsStore: a.prefsStore, prof: a.prof,
		accountWorkspace: newAccountWorkspace(), accountRev: a.accountRev,
		startupState: a.startupState, addingAccount: core.NewSignal(cx, false), loggingOut: core.NewSignal(cx, false),
		schemes: a.schemes, headerActions: a.headerActions, composerMarkdownMode: a.composerMarkdownMode,
		rightSidebarWidth: a.rightSidebarWidth, leftRoomWidth: a.leftRoomWidth, spaceRailCollapsed: a.spaceRailCollapsed,
		imagePackUploads: a.imagePackUploads, imagePackSubscriptionsPending: a.imagePackSubscriptionsPending,
		exportJob: a.exportJob, downloadsOpen: a.downloadsOpen, notifyPermission: a.notifyPermission,
		modalRev: core.NewSignal(cx, uint64(0)), modalState: newModalState(cx),
	}
	b.bindChatPane(paneID)
	b.onSelectRoom, b.onSelectInvite = b.selectRoom, b.selectInvite
	b.rawWidth = core.NewMemo(cx, func() float32 { return float32(cx.Env().Window().Width) })
	b.rebindSessionInPlace(sess)
	b.initAccountPrefs(cx)
	b.SetTranslationSecrets(a.translationSecrets)
	b.SetOfflineTranslation(a.offlineCatalog, a.offlineRuntime)
	b.SetTranscription(a.transcriptionCatalog, a.transcriptionRuntime)
	b.initTranslation(cx, b.effectiveTranslationPrefs())
	b.initTranscription(cx, a.transcriptionPrefs.GetUntracked())
	b.initChatPane(cx, sess.ID, state.SpaceIDHome, room)
	env := kit.EnvFor(cx)
	env.ContextMenuOpened = b.selection.cancelHold
	kit.ProvideEnv(cx, env)
	if w == a.WindowController {
		b.activePane, b.addingAccount, b.loggingOut = a.activePane, a.addingAccount, a.loggingOut
	}
	b.activePane.Set(paneChat)
	b.mountPane(cx)
	return &b.ChatPane
}

func (p *ChatPane) mountPane(cx *core.Scope) {
	a := p.ui
	if a.panes == nil {
		a.panes = make(map[string]*ChatPane)
	}
	a.panes[p.paneID] = p
	if a.activeChat.GetUntracked() == nil {
		p.activate()
	}
	p.composer.restoreDraft(a.composerDraft(composerTarget{Room: p.selectedRoom.GetUntracked()}))
	var svc backend.Service
	cx.Effect(func() {
		a.observeService()
		room := p.selectedRoom.Get()
		if p.previewRoom.Get() != nil {
			room = ""
		}
		if svc != p.matrix {
			if svc != nil {
				svc.ClearRoomView(p.paneID)
			}
			svc = p.matrix
		}
		if svc == nil {
			return
		}
		visible := p.onScreen() && !p.chatInviteOpen()
		svc.SetRoomView(mxmodel.RoomView{PaneID: p.paneID, RoomID: room, Visible: visible, Reading: visible && p.readingWindow()})
	})
	cx.Cleanup(func() {
		delete(a.panes, p.paneID)
		if a.activeChat.GetUntracked() == p {
			a.activeChat.Set(nil)
		}
		a.closeThread()
		p.composer.release()
		p.threadComposer.release()
		p.chatView.CancelJump()
		if svc != nil {
			svc.ClearRoomView(p.paneID)
		} else if p.store != nil {
			room := p.selectedRoom.GetUntracked()
			p.store.WithTrackedLock(func(st *state.Store) { st.ClosePaneLocked(room, p.paneID) })
		}
	})
}

func (a *App) refreshPanes(accountID string) {
	for _, p := range a.panes {
		if p.paneID == mxmodel.MainPaneID {
			continue
		}
		b := p.ui
		key := b.activeAccountKey()
		if a.accounts != nil {
			sess := a.accounts.Session(key)
			// Removing an account publishes a change for its successor.
			if sess == nil && a.splitPane() == p {
				a.closeSplitChat()
				continue
			}
			if sess == nil && b.detachedChat() {
				if !a.accounts.IsMigrating() {
					p.window.Close()
					a.dropAccountDrafts(key)
				}
				continue
			}
			if accountID != "" && key != accountID {
				continue
			}
			if sess == nil {
				b.deselectRoom()
				b.session = nil
				b.matrix = nil
				b.notifyServiceChanged()
				b.dropAccountDrafts(b.activeAccountKey())
				continue
			}
			if sess != p.session || sess.Service != b.matrix || sess.Store != b.store {
				b.closeThread()
				b.chatView.ResetForAccountSwitch()
				b.rebindSessionInPlace(sess)
				b.notifyServiceChanged()
			}
		}
		if b.detachedChat() && (!readAccount(b, loggedInAndVerified) || b.sessionEnded()) {
			p.window.Close()
			continue
		}
		b.syncUIOnStateChange()
		if b.rootCx.Disposed() {
			continue
		}
		if b.detachedChat() && b.selectedRoom.GetUntracked() == "" {
			p.window.Close()
			continue
		}
		b.notifyStoreChange()
	}
}

func (p *ChatPane) chatAnchor(room id.RoomID) paneAnchor { return p.anchors[room] }
func (p *ChatPane) chatSetAnchor(room id.RoomID, next paneAnchor, immediate bool) bool {
	if p.paneID == mxmodel.MainPaneID {
		svc := p.chatLocalMatrix()
		return svc != nil && svc.SetScrollAnchor(room, p.paneID, next.event, next.offset, immediate)
	}
	if next == p.anchors[room] {
		return false
	}
	if next.event == "" {
		delete(p.anchors, room)
	} else {
		if p.anchors == nil {
			p.anchors = make(map[id.RoomID]paneAnchor)
		}
		p.anchors[room] = next
	}
	return true
}

func (p *ChatPane) activate() {
	// In Book the room list can replace the primary while the other pane stays interactive.
	if p.split != nil && p.split.GetUntracked() == p && p.activePane.GetUntracked() == paneRooms {
		p.activePane.Set(paneChat)
	}
	if w := p.WindowController; w.activeChat.GetUntracked() != p {
		w.activeChat.Set(p)
	}
}

func (p *ChatPane) chatPaneID() string { return p.paneID }

func (p *ChatPane) chatTransitioning() bool {
	return p.roomTransitioning != nil && p.roomTransitioning.GetUntracked()
}

// chatEndTransition ends the push gate at once: another room, a send or a
// drag needs the pane live now.
func (p *ChatPane) chatEndTransition() {
	if p.chatTransitioning() {
		p.roomTransitioning.Set(false)
	}
}

// gateRoomPush holds non-urgent timeline work for the navSlideDuration push
// from the room list into the conversation. Popping back and reduced motion
// slide nothing in, so they set no gate.
func (p *ChatPane) gateRoomPush(cx *core.Scope) {
	timer := kit.NewScopeTimer(cx)
	pushed := func() bool { return p.activePane.Get() == paneChat }
	prev := core.Untracked(cx, pushed)
	cx.Effect(func() {
		now := pushed()
		active := cx.Env().Lifecycle() == core.LifecycleActive
		was := prev
		prev = now
		cx.Untrack(func() {
			switch {
			case !active || !now:
				timer.Cancel()
				p.chatEndTransition()
			case now && !was && !cx.Env().ReduceMotion():
				p.roomTransitioning.Set(true)
				timer.After(navSlideDuration, p.chatEndTransition)
			}
		})
	})
	cx.Cleanup(func() {
		timer.Cancel()
		p.chatEndTransition()
	})
}
func (p *ChatPane) chatIgnoredMessagesMode() config.IgnoredMessageMode {
	return p.ui.chatIgnoredMessagesMode()
}
func (p *ChatPane) chatHidesJoinLeaves() bool              { return p.ui.chatHidesJoinLeaves() }
func (p *ChatPane) chatHidesDeletedMessages() bool         { return p.ui.chatHidesDeletedMessages() }
func (p *ChatPane) chatComposerExpanded() bool             { return p.ui.chatComposerExpanded() }
func (p *ChatPane) collapseChatComposer()                  { p.ui.collapseChatComposer() }
func (p *ChatPane) previewFor(room id.RoomID) *roomPreview { return p.ui.previewFor(room) }
func (p *ChatPane) chatRootScope() *core.Scope             { return p.ui.chatRootScope() }
func (p *ChatPane) isSinglePane() bool                     { return p.ui.isSinglePane() }
func (p *ChatPane) showToast(msg string)                   { p.ui.showToast(msg) }
func (p *ChatPane) navigateRoom(room id.RoomID)            { p.ui.navigateRoom(room) }
func (p *ChatPane) highlightMessage(event id.EventID)      { p.ui.highlightMessage(event) }
func (p *ChatPane) clearMessageSelectionPress()            { p.ui.clearMessageSelectionPress() }
