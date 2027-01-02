// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/translation"
	"crychic/internal/ui/kit"
)

func TestMessageRowMemberPowerCache(t *testing.T) {
	t.Parallel()
	const room, other = id.RoomID("!one:example.org"), id.RoomID("!two:example.org")
	const alice = id.UserID("@alice:example.org")
	store := state.NewStore()
	store.WithLock(func(st *state.Store) {
		st.Rooms[room] = &state.Room{ID: room}
		st.Rooms[other] = &state.Room{ID: other}
		st.Members[room] = []state.Member{{UserID: alice, PowerLevel: 50}}
		st.Members[other] = []state.Member{{UserID: alice, PowerLevel: 100}}
	})
	var cache memberPowerCache
	first := cache.room(store, room)
	if first == nil || first.levels[alice] != 50 || first.levels["@bob:example.org"] != 0 {
		t.Fatalf("initial index = %+v", first)
	}
	if got := cache.room(store, other); got == nil || got.levels[alice] != 100 {
		t.Fatalf("other room index = %+v", got)
	}
	if cache.room(store, room) != first {
		t.Fatal("rebuilt the index at the same member revision")
	}
	store.WithLock(func(st *state.Store) {
		st.Members[room][0].PowerLevel = -1
		st.MembersRev[room]++
	})
	if next := cache.room(store, room); next == nil || next == first || next.levels[alice] != -1 || first.levels[alice] != 50 {
		t.Fatalf("indexes before and after revision: %+v, %+v", first, next)
	}
	store.WithLock(func(st *state.Store) { st.Rooms[room].DMUserID = alice })
	if cache.room(store, room) != nil {
		t.Fatal("DM retained a sender badge index")
	}
	second := state.NewStore()
	second.WithLock(func(st *state.Store) { st.Rooms[other] = &state.Room{ID: other} })
	if got := cache.room(second, other); got == nil || got.levels[alice] != 0 {
		t.Fatalf("reused another account's power levels: %+v", got)
	}
}

func TestMessageRowSenderFollowsRoomRevisions(t *testing.T) {
	t.Parallel()
	message := &state.Message{RoomID: "!room:example.org", Sender: "@alice:example.org"}
	app := newUnmountedTestApp()
	app.store = state.NewStore()
	app.store.WithLock(func(st *state.Store) {
		st.Rooms[message.RoomID] = &state.Room{ID: message.RoomID}
		st.Members[message.RoomID] = []state.Member{{UserID: message.Sender, PowerLevel: 50}}
	})
	var power, reads int
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		app.rootCx = cx
		app.rev = core.NewSignal(cx, uint64(0))
		app.selectedRoom = core.NewSignal(cx, message.RoomID)
		app.roomListRev = core.NewSignal(cx, uint64(0))
		app.activeRoomTimelineRev = core.NewSignal(cx, uint64(0))
		level := app.rowSenderPowerLevel(cx, func() *state.Message {
			reads++
			return message
		})
		cx.Effect(func() { power = level.Get() })
		return core.View{}
	})
	ui.Settle()
	if power != 50 {
		t.Fatalf("initial power = %d", power)
	}
	app.rev.Set(1)
	app.roomListRev.Set(1)
	app.activeRoomTimelineRev.Set(1)
	ui.Settle()
	if power != 50 || reads != 1 {
		t.Fatalf("unchanged members: power = %d, reads = %d", power, reads)
	}
	app.store.WithLock(func(st *state.Store) {
		st.Members[message.RoomID][0].PowerLevel = 100
		st.MembersRev[message.RoomID]++
	})
	app.activeRoomTimelineRev.Set(2)
	ui.Settle()
	if power != 100 {
		t.Fatalf("updated power = %d", power)
	}
	app.store.WithLock(func(st *state.Store) { st.Rooms[message.RoomID].DMUserID = message.Sender })
	app.roomListRev.Set(2)
	ui.Settle()
	if power != 0 {
		t.Fatalf("DM power = %d", power)
	}
}

func TestMessageRowSharesPendingReactionProjection(t *testing.T) {
	t.Parallel()
	app := newUnmountedTestApp()
	var slot *core.Signal[*state.Message]
	var reactions *core.Memo[[]state.Reaction]
	reads := 0
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		app.messageOps = kit.NewKeyedValues[messageOp, int](cx)
		slot = core.NewSignal(cx, &state.Message{EventID: "$one", Reactions: []state.Reaction{{Key: "x", Count: 2}}})
		reactions = app.rowReactions(cx, func() *state.Message {
			reads++
			return slot.Get()
		})
		return core.View{}
	})
	ui.Settle()
	finish := app.beginMessageOp(reactionOp("$one", "b"))
	app.beginMessageOp(reactionOp("$one", "a"))
	app.beginMessageOp(reactionOp("$one", "x"))
	app.beginMessageOp(reactionOp("$two", "z"))
	want := []state.Reaction{{Key: "x", Count: 2}, {Key: "a", Reacted: true}, {Key: "b", Reacted: true}}
	for range 4 {
		if got := reactions.Get(); !slices.Equal(got, want) || reads != 1 {
			t.Fatalf("reactions = %+v, reads = %d, want %+v in one read", got, reads, want)
		}
	}
	finish()
	if got := reactions.Get(); !slices.Equal(got, want[:2]) || reads != 2 {
		t.Fatalf("after finishing reaction: %+v, reads = %d", got, reads)
	}
	slot.Set(&state.Message{EventID: "$two"})
	if got := reactions.Get(); len(got) != 1 || got[0].Key != "z" || reads != 3 {
		t.Fatalf("recycled row: %+v, reads = %d", got, reads)
	}
	slot.Set(&state.Message{EventID: "$two", IsIgnored: true})
	if got := reactions.Get(); len(got) != 0 {
		t.Fatalf("ignored row: %+v", got)
	}
}

func TestMessageRowLazyLanguageBindings(t *testing.T) {
	stubMediaSupport(t)
	const room = id.RoomID("!room:example.org")
	plain := &state.Message{RoomID: room, EventID: "$plain", Body: "Hello"}
	voice := &state.Message{
		RoomID: room, EventID: "$voice", IsVoice: true, MsgType: string(event.MsgAudio),
		MediaMXC: "mxc://example.org/voice", MediaMime: "audio/ogg", Body: "voice.ogg", MediaFilename: "voice.ogg",
	}
	app := newUnmountedTestApp()
	app.translator = newTestMessageTranslator()
	var slot *core.Signal[*state.Message]
	var translated messageTranslation
	var transcript messageTranscription
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		app.rootCx = cx
		app.initTranslation(cx, config.TranslationPrefs{Enabled: true, TargetLanguage: "fr"})
		app.initTranscription(cx, config.TranscriptionPrefs{Enabled: true})
		slot = core.NewSignal(cx, plain)
		readTranslation := app.bindRowTranslation(cx, slot.Get)
		readTranscript := app.bindRowTranscription(cx, slot.Get)
		cx.Effect(func() { translated, transcript = readTranslation(), readTranscript() })
		return core.View{}
	})
	ui.Settle()
	if len(app.translations) != 0 || len(app.transcriptions) != 0 || !translated.Hidden || !transcript.Hidden {
		t.Fatal("idle text allocated event signals or showed a result")
	}
	slot.Set(voice)
	ui.Settle()
	signal := app.transcriptions[transcriptionMessageRef(voice)]
	if signal == nil || len(app.transcriptions) != 1 || len(app.translations) != 0 {
		t.Fatal("voice row should only bind transcription")
	}
	signal.Set(messageTranscription{
		FileKey: mxmedia.FileKey(voice.MediaMXC, voice.MediaFile), Language: app.transcriptionPrefs.Get().Language, Text: "Meet at three",
	})
	ui.Settle()
	if transcript.Text != "Meet at three" {
		t.Fatalf("transcript = %+v", transcript)
	}
	slot.Set(&state.Message{RoomID: room, EventID: voice.EventID, IsRedacted: true})
	ui.Settle()
	if !transcript.Hidden || signal.Get().Text != "" {
		t.Fatal("redacted voice message kept its transcript")
	}
	slot.Set(plain)
	ui.Settle()
	if !transcript.Hidden || len(app.transcriptions) != 1 || len(app.translations) != 0 {
		t.Fatal("recycled text row kept the previous result or allocated an idle signal")
	}
	app.translationFor(plain).Set(messageTranslation{Body: plain.Body, Format: translation.TextPlain, Target: "fr", Text: "Bonjour"})
	ui.Settle()
	if translated.Text != "Bonjour" || len(app.translations) != 1 {
		t.Fatalf("manual translation did not wake the row: %+v", translated)
	}
	slot.Set(&state.Message{RoomID: room, EventID: plain.EventID, IsRedacted: true})
	ui.Settle()
	if !translated.Hidden || app.translationFor(plain).Get().Text != "" || len(app.transcriptions) != 1 {
		t.Fatal("redacted row retained a translation or bound transcription")
	}
}

func TestMessageRowHeadBodyYZeroChurnAndReplyCleanup(t *testing.T) {
	t.Parallel()
	st := state.NewStore()
	rid := id.RoomID("!head-body-y:example.org")
	base := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@me:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "General", HistoryStart: state.HistoryReached}
		s.Timelines[rid] = []*state.Message{
			{
				EventID: "$m1", RoomID: rid, Sender: "@alice:example.org", SenderName: "Alice", SenderAbbr: "A",
				MsgType: "m.text", Body: "hello without reply", Timestamp: base,
			},
			{
				EventID: "$m2", RoomID: rid, Sender: "@bob:example.org", SenderName: "Bob", SenderAbbr: "B",
				MsgType: "m.text", Body: "second plain message", Timestamp: base.Add(time.Minute),
			},
		}
		s.TimelineRev[rid] = 1
	})

	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(900, 600))
	waitRestored(t, app, a.chatView)

	if got := a.chatView.headBodyYs.Len(); got != 0 {
		t.Fatalf("ordinary messages wrote %d headBodyYs entries, want 0", got)
	}

	_, defaultPadTop := a.messageRowHeadSpacing()
	key1 := chatMessageKey(st.Timelines[rid][0])

	// Adding a reply records the shifted head body Y.
	st.WithLock(func(s *state.Store) {
		s.Timelines[rid][0].ReplyTo = &state.ReplyRef{
			EventID: "$orig", Sender: "@bob:example.org", SenderName: "Bob", SenderAbbr: "B", Snippet: "prev",
		}
		s.TimelineRev[rid]++
	})
	a.NotifyStateChanged()
	app.Settle()

	if got := a.chatView.headBodyYs.Len(); got != 1 {
		t.Fatalf("reply message headBodyYs.Len() = %d, want 1", got)
	}
	if bodyY := a.chatView.headBodyY(key1, defaultPadTop); bodyY <= defaultPadTop+4 {
		t.Fatalf("reply headBodyY = %v, want > %v", bodyY, defaultPadTop+4)
	}

	// Removing the reply deletes the stale entry when body Y returns to defaultPadTop.
	st.WithLock(func(s *state.Store) {
		s.Timelines[rid][0].ReplyTo = nil
		s.TimelineRev[rid]++
	})
	a.NotifyStateChanged()
	app.Settle()

	if got := a.chatView.headBodyYs.Len(); got != 0 {
		t.Fatalf("after reply removal headBodyYs.Len() = %d, want 0", got)
	}
	if bodyY := a.chatView.headBodyY(key1, defaultPadTop); bodyY != defaultPadTop {
		t.Fatalf("after reply removal headBodyY = %v, want default %v", bodyY, defaultPadTop)
	}
}

func TestMessageRowIdleHasNoAnimatedStyle(t *testing.T) {
	t.Parallel()
	st := state.NewStore()
	rid := id.RoomID("!idle-anim:example.org")
	base := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@me:example.org"
		s.Rooms[rid] = &state.Room{ID: rid, Name: "General", HistoryStart: state.HistoryReached}
		s.Timelines[rid] = []*state.Message{
			{
				EventID: "$idle1", RoomID: rid, Sender: "@alice:example.org", SenderName: "Alice", SenderAbbr: "A",
				MsgType: "m.text", Body: "first idle row", Timestamp: base,
			},
			{
				EventID: "$idle2", RoomID: rid, Sender: "@alice:example.org", SenderName: "Alice", SenderAbbr: "A",
				MsgType: "m.text", Body: "compact idle row", Timestamp: base.Add(10 * time.Second),
			},
		}
		s.TimelineRev[rid] = 1
	})

	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(rid)
	app := nsgotest.Start(t, a.Root, nsgotest.Size(900, 600))
	waitRestored(t, app, a.chatView)

	contents := app.QueryMounted("id:message-row-content")
	if len(contents) != 2 {
		t.Fatalf("mounted message-row-content count = %d, want 2", len(contents))
	}
	for i, c := range contents {
		if c.Animated.Has(nsgotest.PropTranslateX) || c.Animated.Set != 0 {
			t.Fatalf("idle message-row-content[%d] has animated style attached (set=%b)", i, c.Animated.Set)
		}
	}

	var checkTree func(*nsgotest.View)
	checkTree = func(v *nsgotest.View) {
		if v.Animated.Has(nsgotest.PropTranslateX) || v.Animated.Set != 0 {
			t.Fatalf("idle view %q (id=%v) unexpectedly has animated style attached (set=%b)", v.Props.TestID, v.ID, v.Animated.Set)
		}
		for _, child := range v.Children {
			checkTree(child)
		}
	}
	for _, row := range app.QueryMounted("id:message-row") {
		checkTree(row)
	}
}

func TestMessageRowSwipeAttachesAndDetachesAnimatedStyle(t *testing.T) {
	t.Parallel()
	a, app := newMessageSwipeApp(t, false)
	a.savePrefs(func(p *config.Preferences) {
		p.SwipeLeft = config.SwipeReply
		p.SwipeRight = config.SwipeReact
	})
	app.Settle()

	if idle := app.Find("id:message-row-content"); idle.Animated.Has(nsgotest.PropTranslateX) {
		t.Fatal("idle row content has animated TranslateX before swipe")
	}

	size := app.Find(swipeRow).Frame.Size
	start := core.Point{X: size.Width / 2, Y: size.Height / 2}
	f := app.Touch(swipeRow, start)
	f.Move(core.Point{X: start.X - 10, Y: start.Y})
	f.Move(core.Point{X: start.X - 35, Y: start.Y})
	app.Advance(0)

	dragged := app.Find("id:message-row-content")
	if !dragged.Animated.Has(nsgotest.PropTranslateX) {
		t.Fatal("swiped row content did not attach animated TranslateX during drag")
	}
	if dragged.Animated.TranslateX >= 0 {
		t.Fatalf("swiped row content TranslateX = %v, want < 0", dragged.Animated.TranslateX)
	}

	f.Lift()
	app.Advance(time.Second)
	app.Settle()

	if settled := app.Find("id:message-row-content"); settled.Animated.Has(nsgotest.PropTranslateX) {
		t.Fatal("row content kept animated TranslateX after swipe reset")
	}
}

func TestMessageRowTrailingMetaSizeToleranceAndReset(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	msgA := &state.Message{
		EventID: "$t1", RoomID: "!room:example.org", Sender: "@alice:example.org", SenderName: "Alice",
		MsgType: "m.text", Body: "first", Timestamp: base,
		Receipts: testReceipts("$t1", base, 1),
	}
	msgB := &state.Message{
		EventID: "$t2", RoomID: "!room:example.org", Sender: "@alice:example.org", SenderName: "Alice",
		MsgType: "m.text", Body: "second", Timestamp: base.Add(time.Minute),
		Receipts: testReceipts("$t2", base, 4),
	}

	var (
		snapSig  *core.Signal[chatRowSnapshot]
		metaSig  *core.Signal[messageMeta]
		sizeSig  *core.LinkedSignal[core.Size]
		sizeRuns int
		rootCx   *core.Scope
	)
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rootCx = cx
		snapSig = core.NewSignalFunc(cx, chatRowSnapshot{Key: "$t1", Kind: chatRowMessage, Msg: msgA}, chatRowSnapshotEqual)
		metaSig = core.NewSignal(cx, messageMeta{trailing: true})
		row := &messageRowContent{
			cx:       cx,
			pool:     chatRowPool{kind: chatRowPoolPlainText},
			snapshot: snapSig.Get,
			meta:     metaSig.Get,
		}
		sizeSig = newTrailingMetaSize(cx, row)
		cx.Effect(func() {
			_ = sizeSig.Get()
			sizeRuns++
		})
		return core.View{}
	})
	ui.Settle()

	est := func() core.Size { return core.Size{Width: 23, Height: 21} }
	runsAfterInit := sizeRuns

	// Sub-1pt delta against the initial estimate must not churn trailingMetaSize.
	if applyTrailingMetaLayout(rootCx, sizeSig, core.Bounds{Size: core.Size{Width: 23.8, Height: 21.6}}, est) {
		t.Fatal("sub-1pt delta from estimate unexpectedly wrote trailingMetaSize")
	}
	ui.Settle()
	if sizeRuns != runsAfterInit || sizeSig.GetUntracked() != (core.Size{}) {
		t.Fatalf("sub-1pt estimate jitter churned signal: runs=%d (want %d), size=%+v", sizeRuns, runsAfterInit, sizeSig.GetUntracked())
	}

	// >= 1pt delta writes the measured size.
	wantSize := core.Size{Width: 36, Height: 21}
	if !applyTrailingMetaLayout(rootCx, sizeSig, core.Bounds{Size: wantSize}, est) {
		t.Fatal(">= 1pt delta did not write trailingMetaSize")
	}
	ui.Settle()
	if got := sizeSig.GetUntracked(); got != wantSize {
		t.Fatalf("measured trailingMetaSize = %+v, want %+v", got, wantSize)
	}
	runsAfterSet := sizeRuns

	// Sub-1pt jitter around the measured size must not churn trailingMetaSize.
	if applyTrailingMetaLayout(rootCx, sizeSig, core.Bounds{Size: core.Size{Width: 35.2, Height: 21.9}}, est) {
		t.Fatal("sub-1pt jitter around measured size unexpectedly wrote trailingMetaSize")
	}
	ui.Settle()
	if sizeRuns != runsAfterSet {
		t.Fatalf("sub-1pt measured jitter churned signal: runs=%d, want %d", sizeRuns, runsAfterSet)
	}

	// Unrelated body change with identical key, meta, and receipt count preserves measurement.
	msgAEditedBody := *msgA
	msgAEditedBody.Body = "first updated"
	snapSig.Set(chatRowSnapshot{Key: "$t1", Kind: chatRowMessage, Msg: &msgAEditedBody})
	ui.Settle()
	if got := sizeSig.GetUntracked(); got != wantSize {
		t.Fatalf("unrelated body update reset trailingMetaSize to %+v, want %+v", got, wantSize)
	}

	// Switching recycled cell to a different message key resets trailingMetaSize cleanly.
	snapSig.Set(chatRowSnapshot{Key: "$t2", Kind: chatRowMessage, Msg: msgB})
	ui.Settle()
	if got := sizeSig.GetUntracked(); got != (core.Size{}) {
		t.Fatalf("recycled cell switch kept stale trailingMetaSize = %+v, want zero", got)
	}

	// Setting a measurement and then changing trailing badge flags resets cleanly too.
	if !applyTrailingMetaLayout(rootCx, sizeSig, core.Bounds{Size: core.Size{Width: 80, Height: 21}}, est) {
		t.Fatal("expected >= 1pt update for msgB")
	}
	ui.Settle()
	metaSig.Set(messageMeta{edited: true, trailing: true})
	ui.Settle()
	if got := sizeSig.GetUntracked(); got != (core.Size{}) {
		t.Fatalf("badge change kept stale trailingMetaSize = %+v, want zero", got)
	}
}
