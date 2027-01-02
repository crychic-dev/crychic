// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/connstate"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func (p *ChatPane) onScreen() bool { return p.onScreenAs(false) }

// onScreenAs with opening set judges a single-pane layout as it will be
// once opening a room pushes the conversation.
func (p *ChatPane) onScreenAs(opening bool) bool {
	a := p.ui
	if a.cx == nil || a.cx.Disposed() || !a.visible() || a.minimized() || a.cx.Env().Lifecycle() != core.LifecycleActive {
		return false
	}
	if !a.paneShown() || a.isSinglePane() && !opening && p.activePane.Get() != paneChat {
		return false
	}
	if a.startupState.Get() != "ready" || a.addingAccount.Get() || a.loggingOut.Get() {
		return false
	}
	if a.accounts != nil {
		_ = a.accountRev.Get()
		if p.session == nil || a.accounts.Session(p.activeAccountID.Get()) != p.session {
			return false
		}
	}
	return !a.sessionEnded() && readAccount(a, func(st *state.Store) bool {
		return loggedInAndVerified(st) && st.Account.SyncFailure.State != connstate.AccountError
	})
}

func (p *ChatPane) readingWindow() bool {
	a := p.ui
	return a.activeChat.Get() == p && a.focused()
}

func (p *ChatPane) chatReading() bool {
	if p.ui == nil || p.ui.activeChat == nil {
		return true
	}
	return p.onScreen() && p.readingWindow() && !p.ui.threadPageOpen() && !p.ui.callStageExpandedInRoom(p.selectedRoom.Get()) && p.previewRoom.Get() == nil
}

func (p *ChatPane) chatReadingRoom(room id.RoomID) bool {
	if p.ui == nil || p.ui.activeChat == nil {
		return true
	}
	return p.onScreenAs(true) && p.readingWindow() && !p.ui.threadPageOpen() && !p.ui.callStageExpandedInRoom(room)
}

func (p *ChatPane) readingThread(room id.RoomID, root id.EventID) bool {
	a := p.ui
	if root == "" || p.threadTimeline == nil || p.threadTimeline.Get().Source.ThreadRootID != root {
		return false
	}
	return p.onScreen() && p.readingWindow() && !p.chatInviteOpen() && p.previewRoom.Get() == nil &&
		p.selectedRoom.Get() == room && p.threadRoot.Get() == root && (a.threadPageOpen() || p.rightPane.Get() == "thread") &&
		!p.threadComposer.expanded.Get() && p.threadNearBottom.Get()
}

func (a *App) readingNotification(n mxmodel.Notification) bool {
	account := n.AccountID
	if account == "" {
		account = a.activeAccountKey()
	}
	for _, p := range a.panes {
		if p.activeAccountID.GetUntracked() != account || n.RoomID == "" {
			continue
		}
		switch {
		case n.IsInvite:
			if p.onScreen() && p.readingWindow() && p.selectedInvite.Get() == n.RoomID {
				return true
			}
		case n.ThreadRoot != "":
			if p.readingThread(n.RoomID, n.ThreadRoot) {
				return true
			}
		default:
			v := p.chatView
			if v.bindCx != nil && !v.bindCx.Disposed() && v.isChatFocused(nil, n.RoomID) &&
				v.IsRestored() && v.IsFollowingBottom() && !v.IsAwayFromBottom() && !v.IsMotionHeld() {
				return true
			}
		}
	}
	return false
}
