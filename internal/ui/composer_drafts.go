// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"unicode/utf8"

	"maunium.net/go/mautrix/id"

	"crychic/internal/mxrich"
	"crychic/internal/state"
)

// A composer target's draft is kept here while its composer shows another
// room or thread, and moves back into the composer when it returns. Each
// account keeps its own drafts until it signs out.

type composerDraft struct {
	content       mxrich.Draft
	replyTo       *state.ReplyRef
	editing       *state.EditRef
	editOrigDraft mxrich.Draft
}

func (cs *composerState) draftSnapshot() composerDraft {
	content := cs.draft.GetUntracked()
	if content.IsEmpty() {
		content = mxrich.Draft{}
	}
	return composerDraft{content: content, replyTo: cs.replyTo.GetUntracked(), editing: cs.editing.GetUntracked(), editOrigDraft: cs.editOrigDraft}
}

func (cs *composerState) restoreDraft(draft composerDraft) {
	cs.stopTyping()
	cs.collapse()
	cs.clearDraftTranslation()
	cs.commandWarning.Set(nil)
	cs.emoteChoice.Set(nil)
	cs.dismissedPreview.Set("")
	cs.draft.Set(draft.content)
	cs.replyTo.Set(draft.replyTo)
	cs.editing.Set(draft.editing)
	cs.editOrigDraft = draft.editOrigDraft
}

// A gallery or scheduled send can finish after its editor is gone. The
// reservation still guards the saved draft until the completion returns.
func (a *AppCore) consumeSentDraft(cs *composerState, lease composerLease, draft mxrich.Draft, reply *state.ReplyRef) bool {
	if !cs.current(lease) {
		slot := a.writers.targets[lease.target]
		if slot != nil && slot.generation == lease.generation && slot.owner == nil {
			a.composerDrafts.Update(lease.target, func(saved composerDraft) composerDraft {
				if saved.editing == nil && saved.content.Equal(draft) {
					saved.content = mxrich.Draft{}
				}
				if saved.replyTo == reply {
					saved.replyTo = nil
				}
				return saved
			})
		}
		return false
	}
	if cs.editing.GetUntracked() != nil || !cs.draft.GetUntracked().Equal(draft) {
		return false
	}
	cs.clearDraftTranslation()
	cs.clearDraft()
	cs.dismissedPreview.Set("")
	if cs.replyTo.GetUntracked() == reply {
		cs.replyTo.Set(nil)
	}
	return true
}

// composerDraft returns the saved draft of target in the active account.
func (a *App) composerDraft(target composerTarget) composerDraft {
	return a.composerDrafts.GetUntracked(a.accountTargetOf(target))
}

// saveComposerDraft keeps draft as target's draft in the active account; an
// empty draft drops it.
func (a *App) saveComposerDraft(target composerTarget, draft composerDraft) {
	a.composerDrafts.Set(a.accountTargetOf(target), draft)
}

// dropRoomDrafts drops the drafts of a room's timeline and threads.
func (a *App) dropRoomDrafts(key accountRoomKey) {
	a.composerDrafts.DeleteFunc(func(t accountTarget) bool {
		return t.accountID == key.accountID && t.Room == key.roomID
	})
}

// dropAccountDrafts drops every draft of an account that signed out.
func (a *App) dropAccountDrafts(accountID string) {
	a.composerDrafts.DeleteFunc(func(t accountTarget) bool { return t.accountID == accountID })
}

// roomListDraftMaxBytes bounds how much of a draft the room list parses: its
// one line shows far less, and a long pasted draft would cost a parse on every
// update of the row.
const roomListDraftMaxBytes = 1024

// roomListDraft returns the saved draft of roomID's timeline in the active
// account, following it and the account, or an empty Draft when it holds no
// visible content.
func (a *App) roomListDraft(roomID id.RoomID) mxrich.Draft {
	saved := a.composerDrafts.Get(a.accountTargetOf(composerTarget{Room: roomID})).content
	if saved.IsBlank() {
		return mxrich.Draft{}
	}
	return saved
}

// clipUTF8 cuts s to at most maxBytes without splitting a character.
func clipUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
