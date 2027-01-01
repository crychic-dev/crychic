// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

// Only the UI thread mutates leases. Sends can outlive both the editor and
// its pane, so a detached writer keeps the target reserved until completion.
type composerOwnership struct {
	next    uint64
	targets map[accountTarget]*composerWriter
}

type composerWriter struct {
	generation     uint64
	owner, waiting *composerState
	sends          int
}

type composerLease struct {
	target     accountTarget
	generation uint64
}

func (cs *composerState) targetKey() accountTarget {
	a := cs.pane.ui
	return accountTarget{accountID: a.activeAccountKey(), composerTarget: composerTarget{Room: a.selectedRoom.GetUntracked(), Thread: cs.threadRoot()}}
}

func (cs *composerState) current(lease composerLease) bool {
	return cs.lease == lease && (cs.pane == nil || lease.generation != 0 && cs.targetKey() == lease.target)
}

func (cs *composerState) focusWriter() {
	if cs.pane == nil {
		return
	}
	cs.pane.activate()
	cs.pane.lastComposer = cs
	key := cs.targetKey()
	a := cs.pane.ui
	if slot := a.writers.targets[key]; slot != nil {
		if slot.owner == cs {
			slot.waiting = nil
		} else {
			cs.claim()
		}
	}
}

func (cs *composerState) claim() bool {
	if cs.pane == nil {
		return true
	}
	key := cs.targetKey()
	if cs.pane.ui.panes[cs.pane.paneID] != cs.pane || key.Room == "" || (!cs.isMain() && key.Thread == "") {
		return false
	}
	if cs.current(cs.lease) {
		return true
	}
	a := cs.pane.ui
	writers := &a.writers
	slot := writers.targets[key]
	if slot == nil {
		if writers.targets == nil {
			writers.targets = make(map[accountTarget]*composerWriter)
		}
		slot = &composerWriter{}
		writers.targets[key] = slot
	} else {
		prev := slot.owner
		if slot.sends != 0 || prev != nil && (prev.composing || prev.voiceUntracked().active()) {
			slot.waiting = cs
			return false
		}
		if prev != nil {
			prev.flushWriter()
			prev.restoreDraft(composerDraft{})
		}
		cs.restoreDraft(a.composerDrafts.GetUntracked(key))
	}
	writers.next++
	slot.generation, slot.owner, slot.waiting = writers.next, cs, nil
	cs.lease = composerLease{target: key, generation: slot.generation}
	return true
}

func (cs *composerState) flushWriter() {
	cs.pane.ui.composerDrafts.Set(cs.lease.target, cs.draftSnapshot())
	cs.lease = composerLease{}
	cs.composing = false
	cs.stopTyping()
	cs.clearDraftTranslation()
}

func (cs *composerState) release() {
	if cs.pane == nil {
		return
	}
	a := cs.pane.ui
	key := cs.targetKey()
	if cs.lease.generation != 0 {
		key = cs.lease.target
	}
	slot := a.writers.targets[key]
	if slot == nil {
		return
	}
	if slot.waiting == cs {
		slot.waiting = nil
	}
	if slot.owner != cs {
		return
	}
	cs.flushWriter()
	slot.owner = nil
	cs.leaveVoice()
	a.handoffWriter(key, slot)
}

func (a *AppCore) handoffWriter(key accountTarget, slot *composerWriter) {
	if slot.sends != 0 {
		return
	}
	if next := slot.waiting; next != nil && next.targetKey() == key {
		next.claim()
	} else if slot.owner == nil {
		delete(a.writers.targets, key)
		// A pane can outlive the last writer without ever gaining focus. Replace
		// its old preview even when the last send left an empty draft.
		for _, p := range a.panes {
			cs := p.composer
			if key.Thread != "" {
				cs = p.threadComposer
			}
			if cs.targetKey() == key {
				cs.restoreDraft(a.composerDrafts.GetUntracked(key))
			}
		}
	}
}

func (cs *composerState) resumeHandoff() {
	if cs.lease.generation == 0 {
		return
	}
	a := cs.pane.ui
	if slot := a.writers.targets[cs.lease.target]; slot != nil && slot.owner == cs {
		a.handoffWriter(cs.lease.target, slot)
	}
}

func (cs *composerState) compositionChanged(composing bool) {
	if composing && !cs.claim() {
		return
	}
	cs.composing = composing
	if !composing {
		cs.resumeHandoff()
	}
}

func (cs *composerState) startSend() func() {
	if cs.pane == nil {
		return func() {}
	}
	a := cs.pane.ui.AppCore
	key := cs.lease.target
	slot := a.writers.targets[key]
	if slot == nil || slot.owner != cs || slot.generation != cs.lease.generation {
		panic("composer send without ownership")
	}
	slot.sends++
	return func() {
		slot.sends--
		a.handoffWriter(key, slot)
	}
}
