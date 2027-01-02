// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"os"
	"path/filepath"
	"testing"

	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

func TestComposerOwnershipHandoffSend(t *testing.T) {
	t.Parallel()
	a, app, _, room, msgs := newPaneApp(t)
	b := mountSibling(t, a, app, nil, room)
	rec := &composerRecorder{calls: make(chan composerSendCall, 4)}
	serviceFor(b.ui).ComposerAPI = rec
	a.composer.setText("caption")
	a.startReplyToMessage(a.composer, msgs[1])
	target := a.composerTargetOf(a.composer)
	file := addReadyFile(a, target, "report")
	old := a.composer.lease
	b.composer.focusWriter()
	if a.composer.current(old) || b.composer.lease.generation <= old.generation || a.composer.markdown() != "" || b.composer.markdown() != "caption" || b.composer.replyTo.Get().EventID != msgs[1].EventID {
		t.Fatal("handoff lost the draft or kept an old writer")
	}
	send := func() { b.ui.sendComposer(b.ui.cx, b.composer, true, func(id.RoomID) {}) }
	send()
	send()
	call := rec.next(t)
	waitUntil(t, app, "submission finished", func() bool { return a.writers.targets[b.composer.targetKey()].sends == 0 })
	if call.room != room || call.media != file.Uploaded || call.text != "caption" || call.rel.ReplyTo.EventID != msgs[1].EventID || len(rec.calls) != 0 || len(a.roomUploadIDs(target)) != 0 {
		t.Fatalf("attachment or caption sent incorrectly: %+v", call)
	}
}

func TestComposerOwnershipIdleSibling(t *testing.T) {
	t.Parallel()
	a, app, _, room, _ := newPaneApp(t)
	b := mountSibling(t, a, app, nil, room)
	a.composer.setText("one")
	a.deselectRoom()
	if b.composer.markdown() != "one" {
		t.Fatal("closing the writer lost the draft")
	}
	a.selectRoom(room)
	b.composer.setText("")
	b.ui.deselectRoom()
	a.composer.focusWriter()
	if a.composer.markdown() != "" {
		t.Fatal("passive editor revived a cleared draft")
	}
}

func TestComposerOwnershipDeferred(t *testing.T) {
	t.Parallel()
	a, app, _, room, _ := newPaneApp(t)
	b := mountSibling(t, a, app, nil, room)
	for _, kind := range []string{"composition", "voice", "submission"} {
		a.composer.setText(kind)
		old := a.composer.lease
		var finish func()
		switch kind {
		case "composition":
			a.composer.compositionChanged(true)
			finish = func() { a.composer.compositionChanged(false) }
		case "voice":
			a.composer.setVoice(voiceView{phase: voiceRecording})
			finish = a.composer.discardVoice
		case "submission":
			finish = a.composer.startSend()
		}
		b.composer.focusWriter()
		if !a.composer.current(old) || b.composer.claim() {
			t.Fatalf("handoff during %s", kind)
		}
		finish()
		if a.composer.current(old) || !b.composer.current(b.composer.lease) || b.composer.markdown() != kind {
			t.Fatalf("draft lost after %s", kind)
		}
	}
	edit := &state.EditRef{EventID: "$original"}
	b.composer.editing.Set(edit)
	a.composer.focusWriter()
	if a.composer.editing.Get() != edit || b.composer.editing.Get() != nil {
		t.Fatal("edit target did not transfer")
	}
	b.ui.openThread(room, "$root")
	b.threadComposer.setText("thread")
	a.composer.setVoice(voiceView{phase: voiceStarting})
	b.threadComposer.setVoice(voiceView{phase: voiceStarting})
	a.yieldVoiceToCall()
	if a.composer.voiceUntracked().active() || b.threadComposer.voiceUntracked().active() {
		t.Fatal("incoming call missed a recorder")
	}
}

func TestComposerOwnershipDetachedDraft(t *testing.T) {
	t.Parallel()
	a, app, _, room, _ := newPaneApp(t)
	b := mountSibling(t, a, app, nil, room)
	b.composer.setText("scheduled")
	lease, original := b.composer.lease, b.composer.draft.Get()
	finish := b.composer.startSend()
	b.ui.deselectRoom()
	a.composer.focusWriter()
	a.consumeSentDraft(b.composer, lease, original, nil)
	finish()
	if a.composer.markdown() != "" || !a.composer.current(a.composer.lease) {
		t.Fatal("detached send left a duplicate draft")
	}
	a.composer.setText("scheduled")
	a.deselectRoom()
	a.consumeSentDraft(b.composer, lease, original, nil)
	a.selectRoom(room)
	if a.composer.markdown() != "scheduled" {
		t.Fatal("stale callback cleared a new draft")
	}
}

func TestComposerOwnershipCloseWithPendingSend(t *testing.T) {
	t.Parallel()
	a, app, _, room, msgs := newPaneApp(t)
	b := mountSibling(t, a, app, nil, room)
	root := msgs[0].EventID
	b.ui.openThread(room, root)
	b.threadComposer.focusWriter()
	b.threadComposer.setText("for the thread")
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	b.dropFiles(b.cx, []string{"file://" + path})
	b.ui.closeThread()
	if len(a.roomUploadIDs(composerTarget{Room: room, Thread: root})) != 1 || len(a.roomUploadIDs(composerTarget{Room: room})) != 0 {
		t.Fatal("file followed the current composer after drop")
	}
	b.composer.setText("next draft")
	old := b.composer.lease
	done := b.composer.startSend()
	app.Surface("title:Sibling").Close()
	app.Settle()
	a.composer.focusWriter()
	if b.composer.current(old) || a.composer.claim() {
		t.Fatal("detached sender lost its reservation")
	}
	done()
	if a.composer.markdown() != "next draft" || !a.composer.current(a.composer.lease) {
		t.Fatal("release missed the waiting writer")
	}
	a.openThread(room, root)
	if a.threadComposer.markdown() != "for the thread" {
		t.Fatal("thread draft lost on close")
	}
}
