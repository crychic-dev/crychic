// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/connstate"
	"crychic/internal/state"
)

func (p *ChatPane) onScreen() bool {
	a := p.ui
	if a.cx == nil || a.cx.Disposed() || !a.visible() || a.minimized() || a.cx.Env().Lifecycle() != core.LifecycleActive {
		return false
	}
	if a.isSinglePane() && p.activePane.Get() != paneChat {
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
