// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix"
	"crychic/internal/mxrich"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

// SyncFromStore reads chatRevSignal even when the timeline stamp is unchanged.
type typingSyncProbe struct {
	chatHost
	reads int
}

func (p *typingSyncProbe) chatRevSignal() *core.Signal[uint64] {
	p.reads++
	return p.chatHost.chatRevSignal()
}

func TestTypingUpdatesOnlySelectedRoomStrip(t *testing.T) {
	t.Parallel()
	const rid = id.RoomID("!typing:example.org")
	a, st, app := newMobileBackTestApp(t, mobileTestEnv(), func(s *state.Store) {
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Lobby"}
		s.Timelines[rid] = openTestMessages(rid, 30)
	})
	a.selectRoom(rid)
	app.Settle()
	probe := &typingSyncProbe{chatHost: a.chatView.host}
	a.chatView.host = probe
	rev := a.rev.GetUntracked()
	st.WithLock(func(s *state.Store) { s.Typing[rid] = []string{"Alice"} })
	st.SetTyping("!other:example.org", []string{"Bob"})
	app.Advance(0)
	if app.Exists("id:chat-typing-strip") {
		t.Fatal("another room's typing update refreshed the selected room")
	}
	st.SetTyping(rid, []string{"Alice"})
	app.Advance(0)
	if !app.Exists("text:" + locales.ChatTypingOne(a.rootCx, "Alice")) {
		t.Fatal("typing update did not show Alice")
	}
	st.SetTyping(rid, []string{"Carol"})
	app.Advance(0)
	if !app.Exists("text:" + locales.ChatTypingOne(a.rootCx, "Carol")) {
		t.Fatal("mounted typing strip did not update")
	}
	if got := a.rev.GetUntracked(); got != rev || probe.reads != 0 {
		t.Fatalf("typing changed timeline dependencies: rev %d -> %d, chatRevSignal reads %d", rev, got, probe.reads)
	}
}

func TestComposerTypingRelease(t *testing.T) {
	t.Parallel()
	a, app, sent, target := newGalleryComposer(t)
	a.matrix = matrix.NewLocalService(a.store).Backend()
	t.Cleanup(func() { a.matrix = nil })
	cs, thread := a.composer, a.threadComposer
	a.threadRoot.Set("$thread")
	start := func(cs *composerState) {
		t.Helper()
		a.composerDraftChanged(cs, mxrich.MarkdownDraft("hi"))
		if cs.typing.publisher != a.matrix.Presence() || cs.typing.room != target.Room || cs.typing.source.Thread != cs.threadRoot() {
			t.Fatalf("wrong typing source: %+v", cs.typing)
		}
	}
	start(cs)
	start(thread)
	a.sendComposer(a.rootCx, cs, true, func(id.RoomID) {})
	if got := sent.next(t); got.text != "hi" || cs.typing.publisher != nil || thread.typing.publisher == nil {
		t.Fatal("sending in the timeline must release just its composer")
	}
	thread.clearDraft()
	if thread.typing.publisher != nil {
		t.Fatal("clearing the thread left its typing active")
	}
	start(cs)
	a.composerDraftChanged(cs, mxrich.Draft{})
	if cs.typing.publisher != nil {
		t.Fatal("deleting the last character left typing active")
	}
	start(cs)
	app.Advance(16 * time.Second)
	if cs.typing.publisher != nil || cs.draft.GetUntracked().IsEmpty() {
		t.Fatal("idle editor should release typing and keep its draft")
	}
	start(cs)
	a.matrix = nil
	a.selectRoom("!r2:example.org")
	if cs.typing.publisher != nil {
		t.Fatal("switching rooms left the old source active")
	}
}

func TestMobileReopenWhileTypingKeepsBottom(t *testing.T) {
	t.Parallel()
	const rid = id.RoomID("!reopen:example.org")
	env := mobileTestEnv()
	a, st, app := newMobileBackTestApp(t, env, func(s *state.Store) {
		s.Rooms[rid] = &state.Room{ID: rid, Name: "Lobby"}
		msgs := openTestMessages(rid, 60)
		msgs[len(msgs)-1].Body = "Newest message"
		s.Timelines[rid] = msgs
		s.Typing[rid] = []string{"Alice"}
	})
	var wantGap, wantBottom core.Points
	for i, step := range []struct {
		typing string
		inset  core.Points
	}{
		{"Alice", 0}, {"Bob", 0}, {"", 24}, {"Bob", 0}, {"", 0}, {"Alice", 24}, {"Bob", 24}, {"Alice", 0},
	} {
		if i > 0 {
			app.Back()
			app.Advance(kit.MotionNav + kit.MotionQuick)
			if a.selectedRoom.GetUntracked() != "" || a.activePane.GetUntracked() != paneRooms {
				t.Fatal("back did not return to room list")
			}
		}
		a.selectRoom(rid)
		app.Advance(0)
		app.Advance(kit.MotionNav / 2)
		var names []string
		if step.typing != "" {
			names = []string{step.typing}
		}
		st.SetTyping(rid, names)
		env.SafeArea.Bottom = step.inset
		app.SetEnvironment(env)
		app.Advance(0)
		app.Advance(kit.MotionNav + kit.MotionQuick)
		if !a.chatView.IsRestored() || !a.chatView.IsFollowingBottom() || a.chatView.IsAwayFromBottom() {
			t.Fatalf("open %d: timeline did not restore bottom follow", i)
		}
		last := app.Find("text:Newest message").WindowFrame()
		list := app.Find("id:chat-timeline-scroll").WindowFrame()
		bottom := list.Origin.Y + list.Size.Height
		stripTop := bottom - a.uiPt(chatTypingStripHeight)
		if step.typing != "" {
			app.Find("text:" + locales.ChatTypingOne(a.rootCx, step.typing))
			stripTop = app.Find("id:chat-typing-strip").WindowFrame().Origin.Y
		} else if app.Exists("id:chat-typing-strip") {
			t.Fatalf("open %d: typing strip did not disappear", i)
		}
		gap := stripTop - (last.Origin.Y + last.Size.Height)
		if i == 0 {
			wantGap, wantBottom = gap, bottom
		}
		t.Logf("open %d: typing=%q inset=%v bottom=%v gap=%v", i, step.typing, step.inset, bottom, gap)
		if gap < 0 || gap < wantGap-1 || gap > wantGap+1 || bottom+step.inset != wantBottom {
			t.Fatalf("open %d: gap=%v bottom=%v, want gap=%v bottom=%v", i, gap, bottom, wantGap, wantBottom-step.inset)
		}
	}
}
