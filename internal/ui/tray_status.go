// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/assets"
	"crychic/internal/config"
	"crychic/internal/state"
)

// The tray also flags explicit mentions and highlights in muted rooms.
func trayRoomState(r *state.Room, level state.RoomNotifyLevel) assets.TrayState {
	if r == nil || r.IsSpace {
		return assets.TrayStateRead
	}
	if r.UnreadHighlights > 0 || r.UnreadMentions > 0 {
		return assets.TrayStateImportant
	}
	if !r.IsUnread() {
		return assets.TrayStateRead
	}
	if roomUnreadBadge(r, level) != unreadBadgeQuiet {
		return assets.TrayStateImportant
	}
	return assets.TrayStateUnread
}

// trayStateForStore reports the highest unread state of one account's open
// store. active selects the active account's pending room notification levels.
func (a *App) trayStateForStore(store *state.Store, prefs *config.AccountPrefsStore, active bool) assets.TrayState {
	if store == nil {
		return assets.TrayStateRead
	}
	highest := assets.TrayStateRead
	store.WithRLock(func(st *state.Store) {
		if len(st.Invites) > 0 {
			highest = assets.TrayStateImportant
			return
		}
		var overrides map[string]config.RoomNotifyOverride
		if !active {
			overrides = prefs.RoomNotifyOverrides()
		}
		for _, r := range st.Rooms {
			if r == nil || r.IsSpace || (!r.IsUnread() && r.UnreadHighlights == 0) || st.HiddenByUpgradeLocked(r) {
				continue
			}
			var level state.RoomNotifyLevel
			if active {
				level = a.displayNotifyLevel(r.ID, r.NotifyLevel)
			} else {
				level = narrowNotifyLevel(r.NotifyLevel, overrides[string(r.ID)])
			}
			if next := trayRoomState(r, level); next > highest {
				highest = next
				if highest == assets.TrayStateImportant {
					return
				}
			}
		}
	})
	return highest
}

// trayUnreadState returns the highest unread state across all open accounts,
// or the single bound store when no account manager is attached.
func (a *App) trayUnreadState() assets.TrayState {
	if a.accounts != nil {
		highest := assets.TrayStateRead
		activeID := a.activeAccountKey()
		for _, sess := range a.accounts.Sessions() {
			if sess == nil || sess.Store == nil {
				continue
			}
			next := a.trayStateForStore(sess.Store, sess.Prefs, sess.ID == activeID)
			if next > highest {
				highest = next
				if highest == assets.TrayStateImportant {
					return highest
				}
			}
		}
		return highest
	}
	return a.trayStateForStore(a.store, a.accountPrefs(), true)
}

// watchTrayStatus mirrors unread changes into the tray status signal. It is
// idempotent because InstallTray may run before or after Root mounts.
func (a *App) watchTrayStatus(cx *core.Scope) {
	if a.trayStatus == nil || a.trayWatched {
		return
	}
	a.trayWatched = true
	cx.Effect(func() {
		a.observeRoomList()
		a.observeInvites()
		if a.accountRev != nil {
			_ = a.accountRev.Get()
		}
		if a.roomNotifyRev != nil {
			_ = a.roomNotifyRev.Get()
		}
		a.trayStatus.Set(a.trayUnreadState())
	})
}
