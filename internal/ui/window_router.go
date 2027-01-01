// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

type roomDestination struct {
	accountID           string
	roomID              id.RoomID
	eventID, threadRoot id.EventID
	invite              bool
}

func (a *App) focusMain(account string) *App {
	main := a.mainUI
	if a.quitting || main == nil {
		return nil
	}
	if account != "" && (account != main.activeAccountKey() || main.addingAccount.GetUntracked()) && !main.switchAccount(account) {
		return nil
	}
	if main.window != nil {
		main.window.Focus()
	}
	return main
}

func (a *App) returnToCall(instance uint64) {
	if !a.currentCall(instance) {
		return
	}
	if w := a.presentation.detached.GetUntracked(); w != nil {
		w.Focus()
		return
	}
	if a.routeCallRoom(instance) {
		a.presentation.clearSystemPiPDismissal()
		a.presentation.stopSystemPiP()
	}
}

func (a *App) routeCallRoom(instance uint64) bool {
	if !a.currentCall(instance) {
		return false
	}
	st := a.activeCall.GetUntracked()
	main := a.focusMain(st.AccountKey)
	if main == nil {
		return false
	}
	if p := main.splitPane(); p != nil && p.selectedRoom.GetUntracked() == st.RoomID && main.selectedRoom.GetUntracked() != st.RoomID {
		p.activate()
		main = p.ui
	}
	main.openCallRoom()
	return true
}

// Only external activations prefer a detached conversation. The sidebar is
// local navigation, so the same room can also be read in the main window.
func (a *App) destinationPane(d roomDestination) *App {
	var visible *App
	for _, p := range a.panes {
		if p.ui.activeAccountKey() != d.accountID {
			continue
		}
		if d.invite {
			if p.selectedInvite.GetUntracked() != d.roomID {
				continue
			}
		} else if p.selectedRoom.GetUntracked() != d.roomID || p.selectedInvite.GetUntracked() != "" || p.previewRoom.GetUntracked() != nil {
			continue
		}
		if p.role == chatWindow {
			return p.ui
		}
		// A folded-away room is still bound. For two views of the same room,
		// prefer the last one used, regardless of map iteration order.
		if p.ui.splitPane() != nil {
			if visible == nil || p.ui.activeChat.GetUntracked() == p {
				visible = p.ui
			}
		} else if p.onScreen() {
			visible = p.ui
		}
	}
	return visible
}

func (a *App) focusDestination(d roomDestination) *App {
	if a.quitting || d.roomID == "" {
		return nil
	}
	if d.accountID == "" {
		d.accountID = a.activeAccountKey()
	}
	b := a.destinationPane(d)
	if b == nil {
		return a.focusMain(d.accountID)
	}
	b.activate()
	if b.splitPane() != nil {
		b.activePane.Set(paneChat)
	}
	if b.window != nil {
		b.window.Focus()
	}
	return b
}

// Commands need the target room selected before opening its sidebar or dialog.
func (a *App) roomForCommand(room id.RoomID) *App {
	target := a.focusDestination(roomDestination{roomID: room})
	if target != nil {
		target.navigateRoom(room)
	}
	return target
}

func (a *App) routeRoom(d roomDestination) bool {
	b := a.focusDestination(d)
	if b == nil {
		return false
	}
	switch {
	case d.invite:
		var inv state.Invite
		withInvitesStore(b, func(st *state.Store) { inv = st.Invites[d.roomID] })
		if !inv.IsSpace {
			if cur := b.selectedSpace.Get(); cur != state.SpaceIDHome && (cur != state.SpaceIDDMs || !inv.IsDirect) {
				b.navigateSpace(state.SpaceIDHome)
			}
		}
		b.navigateInvite(d.roomID)
	case d.eventID != "" || d.threadRoot != "":
		b.navigateRoom(d.roomID)
		if d.threadRoot != "" {
			b.openThread(d.roomID, d.threadRoot)
		}
		if d.eventID != "" {
			b.jumpToMessage(d.roomID, d.eventID)
		}
	default:
		b.openRoomHere(d.roomID)
	}
	return true
}
