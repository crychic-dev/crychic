// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/mxrich"
	"crychic/internal/state"
)

func TestExpandedComposerKeepsSelectionAndReadingPosition(t *testing.T) {
	t.Parallel()
	a, app, _, rid, _ := newJumpBackTestApp(t, 80, 900, 600, nil)
	a.chatView.PageScroll(a.rootCx, -1)
	app.Settle()
	text := "hello world" + strings.Repeat("\nline", 10)
	a.composer.setText(text)
	app.Settle()
	app.Focus(composerEditorSel)
	sess := a.composer.editor.Session()
	sel := richeditor.TextSelectionAt(sess.State().Doc, 7, 12)
	sess.Dispatch(sess.State().Tr().SetSelection(sel))
	app.Settle()
	field := app.Find(composerEditorSel)
	compact := field.WindowFrame()
	scroll := app.Find("id:chat-timeline-scroll").Offset.Y
	app.Press("id:composer-expand")
	app.Settle()
	if app.Exists("id:chat-timeline-scroll") || a.chatView.isChatFocused(a.rootCx, rid) {
		t.Fatal("covered timeline still visible or being read")
	}
	editor := app.Find(composerEditorSel).WindowFrame()
	controls := app.Find("id:composer-add").WindowFrame()
	if editor.Size.Height < compact.Size.Height*2 || editor.Origin.Y+editor.Size.Height > controls.Origin.Y {
		t.Fatalf("compact %v expanded %v controls %v", compact, editor, controls)
	}
	app.Press("id:composer-toolbar >> label:Bold")
	app.Settle()
	app.Press("id:composer-collapse")
	app.Settle()
	if app.Find(composerEditorSel).ID != field.ID || !composerInputFocused(app) || a.composer.editor.Session() != sess || !sess.State().Selection.Eq(sel) {
		t.Fatal("expansion or formatting replaced the editor, focus or selection")
	}
	if got := a.composer.markdown(); !strings.HasPrefix(got, "hello **world**") {
		t.Fatalf("collapsed draft = %q", got)
	}
	if got := app.Find("id:chat-timeline-scroll").Offset.Y; got != scroll {
		t.Fatalf("timeline moved from %v to %v", scroll, got)
	}
	app.Type(composerEditorSel, "Alice")
	app.Settle()
	if got := a.composer.draft.Get().PlainText(); !strings.HasPrefix(got, "hello Alice") {
		t.Fatalf("continued editing = %q", got)
	}
}

func TestExpandedComposerSendsRichAndPlain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a, app, _, rid, msgs := newJumpBackTestApp(t, 5, 1300, 700, nil)
		spy := &sendKeySpy{calls: make(chan sendKeyCall, 4)}
		serviceFor(a).ComposerAPI = spy
		for _, thread := range []bool{false, true} {
			field := composerEditorSel
			send := "id:chat-composer >> nth=0 >> label:Send message"
			var root id.EventID
			if thread {
				root = msgs[2].EventID
				a.openThread(rid, root)
				app.Settle()
				field = threadComposerEditorSel
				send = "id:chat-composer >> nth=1 >> label:Send message"
			}
			for _, formatted := range []bool{true, false} {
				app.Type(field, "hello")
				app.Key("mod+shift+e")
				app.Settle()
				app.Key("mod+a")
				app.Press("id:composer-toolbar >> label:Bold")
				app.Settle()
				if formatted {
					app.Press(send)
				} else {
					app.RightClick(send)
					app.Advance(0)
					app.Press("text:Send as plain text")
				}
				got := spy.next(t)
				if got.room != rid || got.rel.Thread != root || got.formatted != formatted || got.draft.Doc == nil || got.text != "**hello**" {
					t.Fatalf("thread=%q formatted=%v send=%+v", root, formatted, got)
				}
				content := mxrich.EncodeMatrix(got.draft.Doc, mxrich.EncodeOptions{PlainOnly: !got.formatted})
				if content.Body != "hello" || (content.FormattedBody != "") != formatted {
					t.Fatalf("formatted=%v body=%q html=%q", formatted, content.Body, content.FormattedBody)
				}
				app.Settle()
				if app.Exists("id:composer-toolbar") {
					t.Fatal("still expanded after sending")
				}
			}
		}
	})
}

func TestExpandedComposerKeysAndRoomSwitch(t *testing.T) {
	t.Parallel()
	const other id.RoomID = "!other:example.org"
	a, app, _, rid, msgs := newJumpBackTestApp(t, 5, 900, 600, func(s *state.Store, _ id.RoomID, _ []*state.Message) {
		s.Rooms[other] = &state.Room{ID: other, Name: "Other"}
	})
	a.startReplyToMessage(a.composer, msgs[2])
	app.Settle()
	app.Type(composerEditorSel, "hello")
	app.Key("mod+shift+e")
	app.Settle()
	app.Find("id:composer-toolbar")
	app.Key("enter")
	app.Type(composerEditorSel, "world")
	app.Settle()
	if got := a.composer.draft.Get().RawText(); got != "hello\nworld" {
		t.Fatalf("after Enter: %q", got)
	}
	app.Key("escape")
	app.Settle()
	if app.Exists("id:composer-toolbar") || a.composer.replyTo.Get() == nil || !composerInputFocused(app) {
		t.Fatal("Escape should collapse and keep the reply focused")
	}
	app.Key("mod+shift+e")
	app.Settle()
	a.selectRoom(other)
	app.Settle()
	if app.Exists("id:composer-toolbar") || !a.composer.draft.Get().IsEmpty() {
		t.Fatal("expansion or draft leaked into another room")
	}
	a.selectRoom(rid)
	app.Settle()
	if got := a.composer.draft.Get().RawText(); got != "hello\nworld" || a.composer.replyTo.Get() == nil {
		t.Fatalf("restored reply = %q", got)
	}
}

func TestExpandedComposerMobileBack(t *testing.T) {
	t.Parallel()
	const rid id.RoomID = "!lobby:example.org"
	env := mobileTestEnv()
	a, app := newMobileFullScreenTestApp(t, env, 360, 720, func(s *state.Store) {
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Lobby"}
		s.Timelines[rid] = openTestMessages(rid, 3)
	})
	a.selectRoom(rid)
	app.Settle()
	for _, thread := range []bool{false, true} {
		field, addButton := composerEditorSel, "id:composer-add"
		cs := a.composer
		if thread {
			a.openThread(rid, "$root")
			app.Settle()
			addButton = "id:thread-page >> id:composer-add"
			field = threadComposerEditorSel
			cs = a.threadComposer
		}
		app.Press(addButton)
		app.Settle()
		app.Press("text:Expand editor")
		app.Settle()
		env.KeyboardHeight = 300
		app.SetEnvironment(env)
		app.Settle()
		app.Type(field, "hello")
		app.Key("shift+left")
		app.Settle()
		app.Press("id:composer-toolbar >> label:Bold")
		app.Settle()
		input, add, toolbar := app.Find(field).WindowFrame(), app.Find(addButton).WindowFrame(), app.Find("id:composer-toolbar").WindowFrame()
		if input.Size.Height < 100 || toolbar.Origin.Y+toolbar.Size.Height > input.Origin.Y || input.Origin.Y+input.Size.Height > add.Origin.Y || add.Origin.Y+add.Size.Height > 420 {
			t.Fatalf("thread=%v toolbar=%v input=%v add=%v", thread, toolbar, input, add)
		}
		app.Back()
		env.KeyboardHeight = 0
		app.SetEnvironment(env)
		app.Settle()
		app.Find("id:composer-toolbar")
		app.Back()
		app.Settle()
		if app.Exists("id:composer-toolbar") || a.selectedRoom.Get() != rid || a.threadPageOpen() != thread || cs.markdown() != "hell**o**" {
			t.Fatalf("back lost thread=%v or draft=%q", thread, cs.markdown())
		}
	}
	app.Back()
	app.Settle()
	if a.threadPageOpen() || a.selectedRoom.Get() != rid {
		t.Fatal("back from compact thread should return to room")
	}
}

func TestExpandedComposerMobileSendMenu(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		env := mobileTestEnv()
		env.OS = core.OSIOS
		a, app := newEmojiPanelTestApp(t, env, 390, 844)
		spy := &sendKeySpy{calls: make(chan sendKeyCall, 1)}
		serviceFor(a).ComposerAPI = spy
		app.Press("id:composer-add")
		app.Settle()
		app.Press("text:Expand editor")
		app.Settle()
		app.Type(composerEditorSel, "hello")
		app.Key("shift+left")
		app.Settle()
		app.Press("id:composer-toolbar >> label:Bold")
		app.Settle()
		app.Press("id:composer-emoji-button")
		app.Settle()
		add, panel := app.Find("id:composer-add").WindowFrame(), app.Find("id:composer-emoji-panel").WindowFrame()
		if add.Origin.Y+add.Size.Height > panel.Origin.Y {
			t.Fatalf("emoji panel %v covers buttons %v", panel, add)
		}
		app.Back()
		app.Settle()
		app.Find("id:composer-toolbar")
		app.LongPress("label:Send message")
		app.Settle()
		app.Press("text:Send as plain text")
		if got := spy.next(t); got.formatted || got.draft.PlainText() != "hello" || got.text != "hell**o**" {
			t.Fatalf("long press sent %+v", got)
		}
	})
}

func TestExpandedComposerSwitchThreads(t *testing.T) {
	t.Parallel()
	a, app, _, rid, msgs := newJumpBackTestApp(t, 5, 1300, 700, nil)
	a.openThread(rid, msgs[2].EventID)
	app.Settle()
	app.Type(threadComposerEditorSel, "hello")
	app.Key("mod+shift+e")
	app.Settle()
	if !app.Exists("id:chat-timeline-scroll") || app.Exists("id:thread-timeline-scroll") {
		t.Fatal("expanded thread must cover only the thread")
	}
	a.openThread(rid, msgs[3].EventID)
	app.Settle()
	if !app.Exists("id:thread-timeline-scroll") || !a.threadComposer.draft.Get().IsEmpty() {
		t.Fatal("expansion or draft leaked to a second thread")
	}
	a.openThread(rid, msgs[2].EventID)
	app.Settle()
	if got := a.threadComposer.markdown(); got != "hello" {
		t.Fatalf("restored thread draft = %q", got)
	}
}

func TestExpandedComposerJumpToReply(t *testing.T) {
	t.Parallel()
	a, app, _, _, msgs := newJumpBackTestApp(t, 80, 900, 600, nil)
	a.startReplyToMessage(a.composer, msgs[10])
	app.Settle()
	app.Type(composerEditorSel, "hello")
	app.Key("mod+shift+e")
	app.Settle()
	app.Find("id:composer-toolbar")
	app.Press("label:Jump to replied message")
	app.Settle()
	_, _, height := a.chatView.Metrics()
	top, bottom, ok := rowScreenSpan(a, msgs[10].EventID)
	if !app.Exists("id:chat-timeline-scroll") || !ok || top < 0 || bottom > height || a.composer.markdown() != "hello" {
		t.Fatalf("reply target [%v,%v] in viewport %v, draft=%q", top, bottom, height, a.composer.markdown())
	}
}
