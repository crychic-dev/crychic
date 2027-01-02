// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/config"
	"crychic/internal/state"
)

func foldRect(x, y, w, h core.Points) core.Bounds {
	return core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: w, Height: h}}
}

func TestFoldLayoutCapacity(t *testing.T) {
	t.Parallel()
	size := core.Size{Width: 680, Height: 800}
	for _, tc := range []struct {
		safe core.Edges
		g    core.Geometry
		mode foldPosture
		fits bool
	}{
		{core.Edges{}, core.Geometry{}, flat, true},
		{core.Edges{Left: 41}, core.Geometry{}, flat, false},
		{core.Edges{}, core.Geometry{Obstructions: []core.Obstruction{{Frame: foldRect(300, 0, 0, 800), Separating: true}}}, book, false},
		{core.Edges{}, core.Geometry{Obstructions: []core.Obstruction{{Frame: foldRect(320, 0, 40, 800), Occluding: true}}}, book, true},
		{core.Edges{}, core.Geometry{Regions: []core.Region{{Frame: core.Bounds{Size: size}, Reserved: foldRect(340, 0, 30, 800)}}}, book, false},
		{core.Edges{}, core.Geometry{Obstructions: []core.Obstruction{{Frame: foldRect(300, 0, 0, 800)}}}, flat, true},
		{core.Edges{}, core.Geometry{Regions: []core.Region{{Frame: foldRect(0, 0, 680, 390)}, {Frame: foldRect(0, 410, 680, 390), SafeArea: core.Edges{Left: 45}}}}, tabletop, false},
	} {
		if l := resolveFoldLayout(size, tc.safe, tc.g); l.posture != tc.mode || l.fitsSplit(minChatPaneWidth) != tc.fits {
			t.Errorf("layout %+v, want mode %v fits=%v", l, tc.mode, tc.fits)
		}
	}
}

func TestFoldLayoutBook(t *testing.T) {
	t.Parallel()
	root := core.NewRoot(core.RootOptions{CheckCommits: true, Post: func(func()) {}, Report: func(err error) { t.Error(err) }})
	t.Cleanup(root.Dispose)
	tree := core.NewTree(root, core.ApproxTextEngine{})
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomTablet, Locale: "en-US", ReduceMotion: true, SafeArea: core.Edges{Left: 16, Right: 12}}
	tree.SetEnvironment(env)
	size := core.Size{Width: 900, Height: 720}
	hinge := core.Geometry{
		Regions:      []core.Region{{Frame: foldRect(0, 0, 394, 720)}, {Frame: foldRect(418, 0, 482, 720)}},
		Obstructions: []core.Obstruction{{Frame: foldRect(394, 0, 24, 720), Separating: true, Occluding: true}},
	}
	tree.Resize(size, core.Geometry{})
	st := state.NewStore()
	st.Account = state.AccountState{LoggedIn: true, Verified: true, UserID: "@alice:example.org"}
	st.Rooms[alphaRoom] = &state.Room{ID: alphaRoom, Name: "Alpha"}
	st.Rooms[betaRoom] = &state.Room{ID: betaRoom, Name: "Beta"}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(alphaRoom)
	tree.Mount(a.Root)
	tree.Commit()
	a.openSplitChat(betaRoom)
	tree.Commit()
	p := a.splitPane()
	if p == nil {
		t.Fatal("missing secondary")
	}
	primary, secondary := a.chatView.bindCx, p.chatView.bindCx
	tree.Resize(size, hinge)
	for _, height := range []core.Points{0, 270, 140, 0} {
		env.KeyboardHeight = height
		tree.SetEnvironment(env)
		tree.Commit()
		left, ok1 := a.chatView.columnRef.Bounds()
		right, ok2 := p.chatView.columnRef.Bounds()
		if !ok1 || !ok2 || a.geometry().posture != book || !a.dualChat() || left.Origin.X != 16 || left.Size.Width != 378 || right.Origin.X != 418 || right.Size.Width != 470 {
			t.Fatalf("keyboard %v: left=%+v right=%+v", height, left, right)
		}
	}
	tree.Resize(size, core.Geometry{})
	tree.Commit()
	if a.geometry().posture != flat || !a.dualChat() || primary != a.chatView.bindCx || secondary != p.chatView.bindCx {
		t.Fatal("book transition remounted a conversation")
	}
}

func TestFoldLayoutTabletop(t *testing.T) {
	t.Parallel()
	st := state.NewStore()
	st.Account = state.AccountState{LoggedIn: true, Verified: true, UserID: "@alice:example.org"}
	st.Rooms[alphaRoom] = &state.Room{ID: alphaRoom, Name: "Alpha"}
	st.Rooms[betaRoom] = &state.Room{ID: betaRoom, Name: "Beta"}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(alphaRoom)
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomTablet, Locale: "en-US", ReduceMotion: true}
	var folded *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		view := a.Root(cx)
		folded = core.NewSignal(cx, false)
		a.fold = core.NewMemo(cx, func() foldLayout {
			var g core.Geometry
			s := cx.Env().Window()
			if folded.Get() {
				g = core.Geometry{Regions: []core.Region{{Frame: foldRect(0, 0, s.Width, 400)}, {Frame: foldRect(0, 430, s.Width, 470)}}, Obstructions: []core.Obstruction{{Frame: foldRect(0, 400, s.Width, 30), Horizontal: true, Separating: true}}}
			}
			return resolveFoldLayout(s, cx.Env().SafeArea(), g)
		})
		return view
	}, nsgotest.Size(820, 900), nsgotest.Environment(env))
	a.activeCall.Set(state.ActiveCall{RoomID: alphaRoom, Phase: state.CallConnected})
	a.openSplitChat(alphaRoom)
	app.Settle()
	stage := app.Find("id:call-stage").ID
	folded.Set(true)
	for _, h := range []core.Points{0, 190, 0} {
		env.KeyboardHeight = h
		app.SetEnvironment(env)
		app.Settle()
		s := app.Find("id:call-stage")
		if s.ID != stage || s.WindowFrame() != foldRect(0, 0, 820, 400) || !a.dualChat() || len(app.Query("id:call-stage")) != 1 || app.Exists("id:call-stage-resize") {
			t.Fatalf("stage=%+v at keyboard %v", s.WindowFrame(), h)
		}
		for _, sel := range []string{"id:call-stage-controls", "id:chat-primary >> id:chat-timeline-scroll", "id:chat-secondary >> id:chat-composer"} {
			f := app.Find(sel).WindowFrame()
			if f.Origin.Y < 430 || f.Size.Height <= 0 || f.Origin.Y+f.Size.Height > 900-h {
				t.Fatalf("%s overlaps fold or keyboard: %+v", sel, f)
			}
		}
	}
	folded.Set(false)
	app.Settle()
	if app.Find("id:call-stage").ID != stage {
		t.Fatal("stage rebuilt on unfolding")
	}
	a.openSplitChat(betaRoom)
	app.Settle()
	app.Resize(520, 900)
	app.Settle()
	if app.Exists("id:call-stage") {
		t.Fatal("call stage on an unrelated room")
	}
	app.Resize(820, 900)
	app.Settle()
	if app.Find("id:call-stage").ID != stage {
		t.Error("stage rebuilt after hiding its pane")
	}
	a.activeCall.Set(state.ActiveCall{RoomID: betaRoom, Phase: state.CallConnected})
	app.Settle()
	app.Find("id:chat-secondary >> id:call-stage")
	folded.Set(true)
	app.Settle()
	app.Find("id:chat-secondary >> id:call-stage-controls")
}
