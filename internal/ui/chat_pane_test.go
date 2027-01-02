// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/backend"
	"crychic/internal/config"
	"crychic/internal/matrix/media"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/secretstore/secretstoretest"
	"crychic/internal/state"
)

func newUnmountedTestApp() *App {
	return NewApp(config.Dirs{}, nil, nil)
}

func newPaneApp(t *testing.T) (*App, *nsgotest.App, *state.Store, id.RoomID, []*state.Message) {
	t.Helper()
	const room id.RoomID = "!room:example.org"
	st := state.NewStore()
	st.Account.LoggedIn = true
	st.Account.Verified = true
	st.Account.UserID = "@me:example.org"
	st.Rooms[room] = &state.Room{ID: room, Name: "General", HistoryStart: state.HistoryReached}
	msgs := make([]*state.Message, 50)
	for i := range msgs {
		msgs[i] = &state.Message{EventID: id.EventID(fmt.Sprintf("$m%d", i)), RoomID: room, Sender: "@alice:example.org", Body: fmt.Sprintf("Live %d", i), Timestamp: time.Unix(int64(i+100), 0)}
		st.UpsertMessageLocked(room, msgs[i])
	}
	st.ReadPositions[room] = state.ReadPosition{EventID: msgs[49].EventID, Timestamp: msgs[49].Timestamp}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(room)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { a.BindAppScope(cx); nsgo.SetMainView(cx, a.Root) }, nsgotest.Size(1250, 740), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, ReduceMotion: true, Locale: "en-US"}))
	app.Settle()
	return a, app, st, room, msgs
}

func mountSibling(t *testing.T, a *App, app *nsgotest.App, sess *backend.Session, room id.RoomID) *ChatPane {
	t.Helper()
	if sess == nil {
		sess = &backend.Session{ID: a.activeAccountKey(), Store: a.store, Service: a.matrix, Prefs: a.accountPrefsStore}
	}
	var pane *ChatPane
	a.postToApp(func(*core.Scope) {
		a.openWindow(desktop.WindowOptions{Title: "Sibling", Width: 1220, Height: 740}, func(cx *core.Scope) core.Node {
			pane = a.mountChatPane(cx, a.mountWindow(cx, secondaryWindow), "other", sess, room)
			return core.View{Style: core.Style{Direction: core.Row, FlexGrow: 1}, Children: []core.Node{
				pane.ui.mainPane(cx), core.Show{When: pane.ui.rightSidebarOpen, Then: func(cx *core.Scope) core.Node { return pane.ui.rightSidebar(cx, pane.rightPane) }},
			}}
		})
	})
	app.Settle()
	if pane == nil {
		t.Fatal("sibling did not mount")
	}
	app.SetWindowEnvironment("Sibling", func(e *core.Environment) { e.ReduceMotion = true })
	app.Surface("title:Sibling").FocusWindow()
	app.Settle()
	return pane
}

func jumpPane(t *testing.T, app *nsgotest.App, p *ChatPane, session uint64, from id.EventID) {
	t.Helper()
	rid := p.selectedRoom.Get()
	events := make([]*state.Message, 45)
	for i := range events {
		events[i] = &state.Message{RoomID: rid, EventID: id.EventID(fmt.Sprintf("$old-%d-%d", session, i)), Sender: "@alice:example.org", Body: fmt.Sprintf("history %d/%d", session, i), Timestamp: time.Unix(int64(i+1), 0)}
	}
	loadingServiceFor(p.ui).OpenTimelineFn = openFocusedFn(p.chatStore(), func(_ context.Context, room id.RoomID, target id.EventID) (id.EventID, error) {
		p.chatStore().WithTrackedLock(func(s *state.Store) {
			s.SetFocusedTimelineLocked(room, p.paneID, &state.FocusedTimeline{Session: session, TargetEventID: target, Messages: events, Rev: 1})
		})
		return target, nil
	})
	p.ui.jumpToMessageFrom(rid, events[18].EventID, from)
	waitUntil(t, app, "history landed", func() bool { return p.chatView.IsFocused() && p.chatView.CanJumpBack() })
	app.Settle()
}

func TestChatPaneHistoryAndLiveProgress(t *testing.T) {
	t.Parallel()
	a, app, st, room, msgs := newPaneApp(t)
	b := mountSibling(t, a, app, nil, room)
	jumpPane(t, app, &a.ChatPane, 1, msgs[29].EventID)
	_, top, off, ok := a.chatView.TopPosition()
	if !ok || !b.chatView.IsFollowingBottom() {
		t.Fatal("missing main viewport or sibling not following")
	}
	a.SnapshotActiveAnchor()
	appendLive := func(sender id.UserID, event id.EventID, delta time.Duration) *state.Message {
		msg := &state.Message{RoomID: room, EventID: event, Sender: sender, Timestamp: msgs[49].Timestamp.Add(delta), Body: string(event)}
		st.WithTrackedLock(func(s *state.Store) {
			s.UpsertMessageLocked(room, msg)
			if sender == s.Account.UserID {
				s.AdvanceReadPositionLocked(room, msg, false)
			}
		})
		a.NotifyStateChanged()
		app.Settle()
		return msg
	}
	check := func(latest id.EventID) {
		t.Helper()
		if _, ev, y, ok := a.chatView.TopPosition(); !ok || ev != top || y != off {
			t.Fatalf("history moved from %s/%v to %s/%v", top, off, ev, y)
		}
		if !b.chatView.IsFollowingBottom() || b.chatView.model.LatestReal.EventID != latest {
			t.Fatalf("sibling did not follow %s", latest)
		}
		st.WithRLock(func(s *state.Store) {
			if pos := s.ReadPositions[room]; pos.EventID != latest || pos.ScrollAnchorID != top || pos.ScrollAnchorOffset != float32(off) {
				t.Errorf("progress/anchor = %+v, want %s at %s/%v", pos, latest, top, off)
			}
		})
	}
	msg := appendLive("@alice:example.org", "$live", time.Minute)
	check(msg.EventID)
	echo := appendLive("@me:example.org", "$echo", 2*time.Minute)
	st.WithTrackedLock(func(s *state.Store) {
		if s.AdoptReadMarkerLocked(room, msg.EventID, msg.Timestamp) {
			t.Error("remote marker regressed progress")
		}
	})
	check(echo.EventID)
	jumpPane(t, app, b, 2, echo.EventID)
	if a.chatView.JumpBackTop().EventID != msgs[29].EventID || b.chatView.JumpBackTop().EventID != echo.EventID {
		t.Fatal("jump histories mixed")
	}
	st.WithRLock(func(s *state.Store) {
		timelines := s.FocusedTimelines[room]
		if timelines[a.paneID].Session != 1 || timelines[b.paneID].Session != 2 {
			t.Error("focused sessions mixed")
		}
	})
}

func TestChatPaneThreadViewsAndClose(t *testing.T) {
	t.Parallel()
	a, app, st, room, msgs := newPaneApp(t)
	b := mountSibling(t, a, app, nil, room)
	x, y := msgs[0].EventID, msgs[1].EventID
	a.openThread(room, x)
	b.ui.openThread(room, y)
	appendReply := func(root id.EventID, i int) id.EventID {
		ev := id.EventID(fmt.Sprintf("$%s-%d", root, i))
		st.WithTrackedLock(func(s *state.Store) {
			s.UpsertThreadMessageLocked(room, &state.Message{RoomID: room, EventID: ev, ThreadRoot: root, Sender: "@alice:example.org", Body: string(ev) + "\nline 2\nline 3", Timestamp: time.Unix(300+int64(i), 0)})
		})
		return ev
	}
	var lastX id.EventID
	for i := range 18 {
		lastX = appendReply(x, i)
	}
	lastY := appendReply(y, 1)
	a.NotifyStateChanged()
	app.Settle()
	check := func(p *ChatPane, want id.EventID) {
		t.Helper()
		if p.threadTimeline == nil || p.threadTimeline.Get().IndexByEventID(want) < 0 {
			t.Fatalf("pane %s did not receive %s", p.paneID, want)
		}
	}
	check(&a.ChatPane, lastX)
	check(b, lastY)
	if a.threadTimeline.Get().IndexByEventID(lastY) >= 0 || b.threadTimeline.Get().IndexByEventID(lastX) >= 0 {
		t.Fatal("thread replies crossed roots")
	}
	b.ui.openThread(room, x)
	app.Settle()
	check(b, lastX)
	b.selection.toggle(lastX)
	app.Scroll("id:thread-timeline-scroll", -420)
	app.Settle()
	if a.selection.contains(lastX) || a.threadNearBottom.Get() || !b.threadNearBottom.Get() {
		t.Fatal("scroll or selection shared between panes")
	}
	a.postToApp(func(cx *core.Scope) { nsgo.SetMainView(cx, nil) })
	app.Settle()
	if a.panes[a.paneID] != nil || a.panes[b.paneID] != b {
		t.Fatal("close lost surviving pane")
	}
	latest := appendReply(x, 46)
	a.NotifyStateChanged()
	app.Settle()
	check(b, latest)
	app.Surface("title:Sibling").Close()
	app.Settle()
	st.WithRLock(func(s *state.Store) {
		if len(s.ThreadTimelines[room]) != 0 {
			t.Error("thread leaked after last pane closed")
		}
	})
}

func TestChatPaneRoomViewAndUploadLifetime(t *testing.T) {
	t.Parallel()
	a, _, alice, _ := newMultiAccountClient(t, &secretstoretest.Memory{})
	const room id.RoomID = "!alpha:example.org"
	a.SetInitialRoom(room)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { a.BindAppScope(cx); nsgo.SetMainView(cx, a.Root) }, nsgotest.Size(1250, 740), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, ReduceMotion: true}))
	a.selectRoom(room)
	app.Settle()
	b := mountSibling(t, a, app, alice, room)
	if got := alice.Service.(interface{ ActiveRoom() id.RoomID }).ActiveRoom(); got != room {
		t.Fatalf("before close: reading %s", got)
	}
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	target := composerTarget{Room: room}
	// Submit and unmount in one turn so even an offline result has to arrive
	// through the account service after the initiating view is gone.
	a.postToApp(func(cx *core.Scope) {
		a.enqueueUploads(target, []core.File{{Path: path, Name: "sample.txt"}})
		nsgo.SetMainView(cx, nil)
	})
	waitUntil(t, app, "offline upload result in surviving pane", func() bool { _, _, failed := b.ui.roomUploadReadiness(target); return failed == 1 })
	if got := alice.Service.(interface{ ActiveRoom() id.RoomID }).ActiveRoom(); got != room || a.panes[a.paneID] != nil {
		t.Fatalf("after main close: reading %s", got)
	}
	app.Surface("title:Sibling").Close()
	app.Settle()
	if got := alice.Service.(interface{ ActiveRoom() id.RoomID }).ActiveRoom(); got != "" {
		t.Fatalf("after last close: still reading %s", got)
	}
}

func TestChatPaneSameRoomAcrossAccounts(t *testing.T) {
	t.Parallel()
	a, _, alice, bob := newMultiAccountClient(t, &secretstoretest.Memory{})
	const room id.RoomID = "!shared:example.org"
	for _, sess := range []*backend.Session{alice, bob} {
		sess.Store.WithTrackedLock(func(s *state.Store) {
			s.Rooms[room] = &state.Room{ID: room, Name: "Shared", HistoryStart: state.HistoryReached}
			s.UpsertMessageLocked(room, &state.Message{RoomID: room, EventID: "$same", Body: "hello", Sender: "@carol:example.org", Timestamp: time.Unix(10, 0)})
		})
	}
	a.SetInitialRoom(room)
	app := nsgotest.StartApp(t, func(cx *core.Scope) { a.BindAppScope(cx); nsgo.SetMainView(cx, a.Root) }, nsgotest.Size(1250, 740), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, ReduceMotion: true}))
	a.selectRoom(room)
	app.Settle()
	b := mountSibling(t, a, app, bob, room)
	a.composer.setText("alice")
	b.composer.setText("bob")
	end := a.beginMessageOp(reactionOp("$same", "x"))
	defer end()
	if !a.messageOpRunning(reactionOp("$same", "x")) || b.ui.messageOpRunning(reactionOp("$same", "x")) || a.composer.markdown() != "alice" || b.composer.markdown() != "bob" {
		t.Fatal("draft or pending op crossed accounts")
	}
	aliceRev, bobRev := a.activeRoomTimelineRev.Get(), b.activeRoomTimelineRev.Get()
	msg := &state.Message{RoomID: room, EventID: "$new", Body: "bob only", Sender: "@carol:example.org", Timestamp: time.Unix(20, 0)}
	bob.Store.WithTrackedLock(func(s *state.Store) { s.UpsertMessageLocked(room, msg) })
	a.onAccountChanged(bob.ID)
	app.Settle()
	if a.activeRoomTimelineRev.Get() != aliceRev || b.activeRoomTimelineRev.Get() == bobRev || b.chatView.model.LatestReal.EventID != msg.EventID {
		t.Fatalf("wrong timeline revisions: %d->%d, %d->%d", aliceRev, a.activeRoomTimelineRev.Get(), bobRev, b.activeRoomTimelineRev.Get())
	}
	b.chatView.markRoomReadUpTo(room, msg, true)
	alice.Store.WithRLock(func(s *state.Store) {
		if s.ReadPositions[room].EventID == msg.EventID {
			t.Error("read position crossed accounts")
		}
	})
	bob.Store.WithRLock(func(s *state.Store) {
		if s.ReadPositions[room].EventID != msg.EventID {
			t.Error("missing sibling read position")
		}
	})
	if a.readingNotification(mxmodel.Notification{RoomID: room, AccountID: alice.ID}) || !a.readingNotification(mxmodel.Notification{RoomID: room, AccountID: bob.ID}) {
		t.Fatal("suppressed notification for wrong account")
	}
	b.ui.navigateRoom("!beta:example.org")
	app.Settle()
	if a.selectedRoom.Get() != room || b.selectedRoom.Get() == room || a.composer.markdown() != "alice" {
		t.Fatal("navigation affected another account")
	}
}

func TestChatPaneRetrySignalsFollowAccountNotifications(t *testing.T) {
	t.Parallel()
	a, _, alice, bob := newMultiAccountClient(t, &secretstoretest.Memory{})
	a.SetInitialRoom("!alpha:example.org")
	app := nsgotest.StartApp(t, func(cx *core.Scope) { a.BindAppScope(cx); nsgo.SetMainView(cx, a.Root) }, nsgotest.Size(1250, 740), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Settle()
	bobMedia := bob.Service.Media().(*media.Manager)
	stub := &stubURLPreviewService{}
	sessionServiceFor(bob).URLPreviewAPI = stub
	b := mountSibling(t, a, app, bob, "!beta:example.org")
	stub.retryGen.Add(1)
	before := b.mediaRetryGen.Get()
	bobMedia.ClearTransientFailures()
	a.onAccountChanged(bob.ID)
	app.Settle()
	if b.mediaRetryGen.Get() != before+1 || b.linkPreviewRetryGen.Get() != 1 {
		t.Fatalf("sibling retry generations = %d, %d", b.mediaRetryGen.Get(), b.linkPreviewRetryGen.Get())
	}
	if a.mediaRetryGen.Get() != alice.Service.Media().RetryGeneration() || a.linkPreviewRetryGen.Get() != 0 {
		t.Fatal("sibling retry crossed accounts")
	}
}
