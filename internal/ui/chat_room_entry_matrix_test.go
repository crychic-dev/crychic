// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

const (
	fsmRoom  = id.RoomID("!entry:example.org")
	fsmOther = id.RoomID("!other-entry:example.org")
)

var fsmT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

type fsmOpenFunc func(ctx context.Context, st *state.Store, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult

// fsmRig drives one chatView without a mounted list. The test plays every
// store notification and list report itself, so each interleaving is exact.
type fsmRig struct {
	a     *App
	st    *state.Store
	v     *chatView
	app   *nsgotest.App
	opens atomic.Int32
	reqs  chan mxmodel.TimelineOpenRequest
	warms *warmLog
}

func newFSMRig(t *testing.T, seed func(s *state.Store), open fsmOpenFunc, configure func(a *App)) *fsmRig {
	t.Helper()
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@me:example.org"
		seed(s)
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(fsmRoom)
	if configure != nil {
		configure(a)
	}
	r := &fsmRig{a: a, st: st, v: a.chatView, reqs: make(chan mxmodel.TimelineOpenRequest, 16), warms: &warmLog{}}
	loadingServiceFor(a).OpenTimelineFn = func(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
		r.opens.Add(1)
		select {
		case r.reqs <- req:
		default:
		}
		return open(ctx, st, req)
	}
	loadingServiceFor(a).WarmRoomBackgroundFn = r.warms.record
	r.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a.selectedRoom = core.NewSignal(cx, fsmRoom)
		a.highlightedEvent = core.NewSignal[id.EventID](cx, "")
		r.v.BindSignals(cx)
		r.v.OnLayout(cx, core.Bounds{Size: core.Size{Width: 800, Height: 600}})
		return core.View{}
	})
	return r
}

// enter delivers the store notification that opens the selected room.
func (r *fsmRig) enter() { r.v.SyncFromStore(nil) }

func (r *fsmRig) settle() {
	for range 4 {
		r.app.Advance(0)
	}
}

func (r *fsmRig) model() *chatTimelineModel { return r.v.modelSig.GetUntracked() }

func (r *fsmRig) phase() chatViewPhase {
	r.v.mu.Lock()
	defer r.v.mu.Unlock()
	return r.v.phase
}

func (r *fsmRig) pin() *chatPinTarget {
	r.v.mu.Lock()
	defer r.v.mu.Unlock()
	return r.v.lastPin
}

func (r *fsmRig) waitOpens(t *testing.T, n int32) {
	t.Helper()
	waitUntil(t, r.app, fmt.Sprintf("%d OpenTimeline calls", n), func() bool { return r.opens.Load() >= n })
}

func (r *fsmRig) requirePin(t *testing.T, event id.EventID, offset core.Points) {
	t.Helper()
	idx := r.model().IndexByEventID(event)
	got, want := r.pin(), chatPinTarget{rowIndex: idx, viewOffset: offset}
	if idx < 0 || got == nil || *got != want {
		t.Fatalf("landing pin = %+v, want %+v at %s", got, want, event)
	}
}

// receive appends an incoming message from Alice and notifies the view.
func (r *fsmRig) receive(evID id.EventID, at time.Time) {
	r.st.WithLock(func(s *state.Store) {
		s.Timelines[fsmRoom] = append(s.Timelines[fsmRoom], &state.Message{
			EventID: evID, RoomID: fsmRoom, Sender: "@alice:example.org", SenderName: "Alice", Body: "incoming", Timestamp: at,
		})
		s.TimelineRev[fsmRoom]++
	})
	r.v.SyncFromStore(nil)
}

func (r *fsmRig) requireLoading(t *testing.T, when string) {
	t.Helper()
	if !r.v.IsLoadingRoom() || !r.v.IsEmpty() {
		t.Fatalf("%s: loading=%v rows=%d, want a loading room with no rows", when, r.v.IsLoadingRoom(), r.model().Len())
	}
}

// fsmSeed puts n read messages from Bob in rid.
func fsmSeed(s *state.Store, rid id.RoomID, prefix string, n int, hydrated bool) {
	msgs := unreadTestMessages(rid, prefix, fsmT0, 0, n)
	s.Rooms[rid] = &state.Room{ID: rid, Name: prefix, TimelineHydrated: hydrated}
	s.Timelines[rid] = msgs
	s.TimelineRev[rid] = 1
	if n > 0 {
		last := msgs[n-1]
		s.ReadPositions[rid] = state.ReadPosition{EventID: last.EventID, Timestamp: last.Timestamp}
	}
}

func fsmSetAnchor(s *state.Store, rid id.RoomID, event id.EventID, offset float32) {
	pos := s.ReadPositions[rid]
	pos.ScrollAnchorID, pos.ScrollAnchorOffset = event, offset
	s.ReadPositions[rid] = pos
}

// fsmSeedEvicted is a room whose 30 loaded messages are only a tail: memory
// cannot land it, and its saved anchor is $ev12.
func fsmSeedEvicted(s *state.Store) {
	fsmSeed(s, fsmRoom, "ev", 30, false)
	fsmSetAnchor(s, fsmRoom, "$ev12", 10)
}

// fsmResolve stands in for OpenTimeline finishing the room's load.
func fsmResolve(_ context.Context, st *state.Store, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
	var res mxmodel.TimelineOpenResult
	st.WithLock(func(s *state.Store) {
		s.Rooms[req.RoomID].TimelineHydrated = true
		res, _ = mxmodel.ResolveLiveTimelineEntryLocked(s, req)
	})
	return res
}

func fsmNoOpen(_ context.Context, _ *state.Store, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
	return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Err: mxmodel.ErrTimelineTargetNotRendered}
}

// fsmGate holds OpenTimeline until the test opens it. Register open with
// t.Cleanup after the app starts, so it runs before the app shuts down.
type fsmGate struct {
	once sync.Once
	ch   chan struct{}
}

func newFSMGate() *fsmGate { return &fsmGate{ch: make(chan struct{})} }

func (g *fsmGate) open() { g.once.Do(func() { close(g.ch) }) }

func (g *fsmGate) then(next fsmOpenFunc) fsmOpenFunc {
	return func(ctx context.Context, st *state.Store, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
		select {
		case <-g.ch:
		case <-ctx.Done():
			return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Err: ctx.Err()}
		}
		return next(ctx, st, req)
	}
}

// warmLog records WarmRoomBackground calls.
type warmLog struct {
	mu    sync.Mutex
	rooms []id.RoomID
}

func (w *warmLog) record(_ context.Context, rid id.RoomID) {
	w.mu.Lock()
	w.rooms = append(w.rooms, rid)
	w.mu.Unlock()
}

func (w *warmLog) count(rid id.RoomID) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, r := range w.rooms {
		if r == rid {
			n++
		}
	}
	return n
}

func warmStarted(v *chatView) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.warmCancel != nil
}

// chatFrame is what the timeline list shows after one reactive flush.
type chatFrame struct {
	room  id.RoomID
	rows  int
	phase chatViewPhase
}

// observeChatFrames records the list's rows after every flush. An effect
// sees only the state a batch ends in, as the list's Count does.
func observeChatFrames(app *nsgotest.App, a *App) *[]chatFrame {
	var frames []chatFrame
	app.Post(func() {
		a.chatRootScope().Effect(func() {
			m, phase := a.chatView.modelSig.Get(), a.chatView.phaseSig.Get()
			f := chatFrame{rows: m.Len(), phase: phase}
			if m != nil {
				f.room = m.Source.RoomID
			}
			frames = append(frames, f)
		})
	})
	app.Advance(0)
	return &frames
}

// newFSMApp mounts the whole app on fsmRoom, n messages in memory.
func newFSMApp(t *testing.T, n int, open fsmOpenFunc, opts ...nsgotest.Option) (*App, *state.Store, *nsgotest.App) {
	t.Helper()
	st := state.NewStore()
	st.WithLock(func(s *state.Store) {
		s.Account.LoggedIn = true
		s.Account.Verified = true
		s.Account.UserID = "@me:example.org"
		fsmSeed(s, fsmRoom, "live", n, true)
		s.RebuildSpacesLocked()
	})
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	a.SetInitialRoom(fsmRoom)
	if open != nil {
		loadingServiceFor(a).OpenTimelineFn = func(ctx context.Context, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
			return open(ctx, st, req)
		}
	}
	app := nsgotest.Start(t, a.Root, append([]nsgotest.Option{nsgotest.Size(1200, 720)}, opts...)...)
	waitUntil(t, app, "room live", a.chatView.IsRestored)
	return a, st, app
}

func viewableRange(v *chatView) (first, last int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.viewableFirst, v.viewableLast
}

func TestRoomEntryFSMInterleavingMatrix(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		run  func(t *testing.T)
	}{
		{"hydrated memory hit lands without OpenTimeline", testEntryMemoryHit},
		{"evicted tail holds until OpenTimeline lands", testEntryEvictedTail},
		{"empty marked-unread room goes live and reads", testEntryEmptyMarkedUnread},
		{"short room pages once live", testEntryShortRoomPages},
		{"near-top landing replays the held top request", testEntryNearTopPages},
		{"same visible index range switch goes live", testEntrySameIndexRange},
		{"saved anchor snapped by OpenTimeline", testEntrySnappedAnchor},
		{"pane anchor in the request", testEntryPaneAnchor},
		{"OpenTimeline within or after the open hold", testEntryHoldOrTimeout},
		{"store notification and callback order", testEntryNotificationOrder},
		{"incoming messages while loading", testEntryIncomingWhileLoading},
		{"late result of a room switched away from", testEntryStaleResultAfterSwitch},
		{"user motion during entry", testEntryUserMotion},
		{"in-room jump keeps the rows", testEntryInRoomJump},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.run(t)
		})
	}
}

func testEntryMemoryHit(t *testing.T) {
	r := newFSMRig(t, func(s *state.Store) { fsmSeed(s, fsmRoom, "ram", 5, true) }, fsmNoOpen, nil)
	r.enter()
	if r.v.IsLoadingRoom() || r.model().IndexByEventID("$ram4") < 0 {
		t.Fatalf("a room in memory did not install its rows at once: loading=%v rows=%d", r.v.IsLoadingRoom(), r.model().Len())
	}
	if got := r.phase(); got != phaseLanding {
		t.Fatalf("phase = %d before the list settles, want phaseLanding", got)
	}
	r.settle()
	if !r.v.IsRestored() {
		t.Fatalf("phase = %d after settling, want phaseLive", r.phase())
	}
	waitUntil(t, r.app, "background warm-up", func() bool { return r.warms.count(fsmRoom) == 1 })
	if n := r.opens.Load(); n != 0 {
		t.Fatalf("%d OpenTimeline calls for a room in memory, want 0", n)
	}
}

func testEntryEvictedTail(t *testing.T) {
	gate := newFSMGate()
	r := newFSMRig(t, fsmSeedEvicted, gate.then(fsmResolve), nil)
	t.Cleanup(gate.open)
	r.enter()
	r.waitOpens(t, 1)
	for i := range 3 {
		r.app.Advance(roomOpenHoldMax)
		r.v.SyncFromStore(nil)
		r.requireLoading(t, fmt.Sprintf("notification %d before OpenTimeline returned", i))
	}
	gate.open()
	waitUntil(t, r.app, "room landed", r.v.IsRestored)
	r.requirePin(t, "$ev12", -10)
	if n := r.opens.Load(); n != 1 {
		t.Fatalf("%d OpenTimeline calls, want 1", n)
	}
}

func testEntryEmptyMarkedUnread(t *testing.T) {
	r := newFSMRig(t, func(s *state.Store) {
		s.Rooms[fsmRoom] = &state.Room{ID: fsmRoom, Name: "Empty", TimelineHydrated: true, HistoryStart: state.HistoryReached, MarkedUnread: true}
	}, fsmNoOpen, nil)
	r.enter()
	// An empty room gets no list report to settle on.
	if !r.v.IsRestored() || !r.v.IsEmpty() {
		t.Fatalf("phase = %d rows = %d after entering an empty room, want phaseLive at once", r.phase(), r.model().Len())
	}
	var marked bool
	r.st.WithRLock(func(s *state.Store) { marked = s.Rooms[fsmRoom].MarkedUnread })
	if marked {
		t.Fatal("landing the empty marked-unread room did not advance its read position")
	}
	if n := r.opens.Load(); n != 0 {
		t.Fatalf("%d OpenTimeline calls, want 0", n)
	}
}

func testEntryShortRoomPages(t *testing.T) {
	for _, asked := range []bool{true, false} {
		t.Run(fmt.Sprintf("list asked while landing=%v", asked), func(t *testing.T) {
			t.Parallel()
			r := newFSMRig(t, func(s *state.Store) { fsmSeed(s, fsmRoom, "short", 2, true) }, fsmNoOpen, nil)
			var pages atomic.Int32
			r.v.SetOnLoadMoreAtStart(func(rid id.RoomID) {
				if rid == fsmRoom {
					pages.Add(1)
				}
			})
			r.enter()
			if !r.model().Source.HasMoreOlder {
				t.Fatal("premise: the short room has older history")
			}
			if asked {
				r.v.OnLoadMoreAtStart()
			}
			if n := pages.Load(); n != 0 {
				t.Fatalf("paged %d times while landing, want 0", n)
			}
			r.settle()
			if !r.v.IsRestored() {
				t.Fatalf("phase = %d, want phaseLive", r.phase())
			}
			if n := pages.Load(); n != 1 {
				t.Fatalf("paged %d times once live, want 1", n)
			}
			r.v.OnLoadMoreAtStart()
			if n := pages.Load(); n != 1 {
				t.Fatalf("paged %d times after the list asked again for the same first row, want 1", n)
			}
		})
	}
}

func testEntryNearTopPages(t *testing.T) {
	for _, tc := range []struct {
		asked bool
		want  int32
	}{{true, 1}, {false, 0}} {
		t.Run(fmt.Sprintf("list asked while landing=%v", tc.asked), func(t *testing.T) {
			t.Parallel()
			r := newFSMRig(t, func(s *state.Store) {
				fsmSeed(s, fsmRoom, "tall", 40, true)
				fsmSetAnchor(s, fsmRoom, "$tall1", 0)
			}, fsmNoOpen, nil)
			var pages atomic.Int32
			r.v.SetOnLoadMoreAtStart(func(rid id.RoomID) {
				if rid == fsmRoom {
					pages.Add(1)
				}
			})
			r.enter()
			if tc.asked {
				// core.List asks once per approach, so the view must keep it.
				r.v.OnLoadMoreAtStart()
				r.v.OnLoadMoreAtStart()
			}
			if n := pages.Load(); n != 0 {
				t.Fatalf("paged %d times while landing, want 0", n)
			}
			r.settle()
			if !r.v.IsRestored() {
				t.Fatalf("phase = %d, want phaseLive", r.phase())
			}
			if n := pages.Load(); n != tc.want {
				t.Fatalf("paged %d times once live, want %d", n, tc.want)
			}
		})
	}
}

func testEntrySameIndexRange(t *testing.T) {
	a, _, app, loads := newRoomOpenTestApp(t)
	v := a.chatView
	waitUntil(t, app, "open room viewable", func() bool {
		first, _ := viewableRange(v)
		return v.IsRestored() && first >= 0
	})
	first, last := viewableRange(v)
	pressSidebarRoom(app, "Ready")
	waitUntil(t, app, "ready room live", func() bool {
		return v.IsRestored() && v.modelSig.GetUntracked().Source.RoomID == openTestReady
	})
	if f, l := viewableRange(v); f != first || l != last {
		t.Fatalf("premise: rows [%d,%d] viewable after the switch, want the same range [%d,%d]", f, l, first, last)
	}
	requireNoLoad(t, loads)
}

func testEntrySnappedAnchor(t *testing.T) {
	for _, exact := range []bool{false, true} {
		t.Run(fmt.Sprintf("exact=%v", exact), func(t *testing.T) {
			t.Parallel()
			anchor, offset, want := id.EventID("$gone"), float32(0), core.Points(0)
			if exact {
				anchor, offset, want = "$ev7", 25, -25
			}
			r := newFSMRig(t, func(s *state.Store) {
				fsmSeed(s, fsmRoom, "ev", 30, false)
				fsmSetAnchor(s, fsmRoom, anchor, 25)
			}, func(_ context.Context, st *state.Store, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
				st.WithLock(func(s *state.Store) { s.Rooms[req.RoomID].TimelineHydrated = true })
				return mxmodel.TimelineOpenResult{
					RoomID: req.RoomID, Branch: mxmodel.TimelineLandSavedAnchor,
					ResolvedEventID: "$ev7", ExactMatch: exact, AnchorOffset: offset,
				}
			}, nil)
			r.enter()
			waitUntil(t, r.app, "room landed", r.v.IsRestored)
			r.requirePin(t, "$ev7", want)
		})
	}
}

func testEntryPaneAnchor(t *testing.T) {
	for _, tc := range []struct {
		pane      string
		usePane   bool
		anchorID  id.EventID
		anchorOff float32
		landsAt   id.EventID
		pinOffset core.Points
	}{
		{mxmodel.MainPaneID, false, "", 0, "$ev9", -3},
		{"split", true, "$ev4", 7, "$ev4", -7},
	} {
		t.Run(tc.pane, func(t *testing.T) {
			t.Parallel()
			r := newFSMRig(t, func(s *state.Store) {
				fsmSeed(s, fsmRoom, "ev", 30, false)
				fsmSetAnchor(s, fsmRoom, "$ev9", 3)
			}, fsmResolve, func(a *App) {
				if tc.pane != mxmodel.MainPaneID {
					a.paneID = tc.pane
					a.anchors = map[id.RoomID]paneAnchor{fsmRoom: {event: "$ev4", offset: 7}}
				}
			})
			r.enter()
			waitUntil(t, r.app, "room landed", r.v.IsRestored)
			var req mxmodel.TimelineOpenRequest
			select {
			case req = <-r.reqs:
			default:
				t.Fatal("no OpenTimeline request")
			}
			if req.PaneID != tc.pane || req.UsePaneAnchor != tc.usePane || req.SavedAnchorID != tc.anchorID || req.SavedAnchorOffset != tc.anchorOff {
				t.Fatalf("request = %+v, want pane %q UsePaneAnchor=%v anchor %q at %v", req, tc.pane, tc.usePane, tc.anchorID, tc.anchorOff)
			}
			r.requirePin(t, tc.landsAt, tc.pinOffset)
		})
	}
}

func testEntryHoldOrTimeout(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprintf("after the hold=%v", late), func(t *testing.T) {
			t.Parallel()
			a, st, app, loads := newRoomOpenTestApp(t)
			pressSidebarRoom(app, "Cold")
			if late {
				app.Advance(roomOpenHoldMax)
				if a.selectedRoom.Get() != openTestCold || !a.chatView.IsLoadingRoom() || !a.chatView.IsEmpty() {
					t.Fatalf("at the limit: selected=%q loading=%v empty=%v, want the cold room loading with no rows",
						a.selectedRoom.Get(), a.chatView.IsLoadingRoom(), a.chatView.IsEmpty())
				}
			} else if got := a.selectedRoom.Get(); got != openTestOpen {
				t.Fatalf("selectedRoom = %q within the hold, want %q kept", got, openTestOpen)
			}
			if got := <-loads; got != openTestCold {
				t.Fatalf("loaded %q, want %q", got, openTestCold)
			}
			hydrateOpenTestRoom(st, openTestCold)
			waitUntil(t, app, "cold room live", func() bool {
				return a.selectedRoom.Get() == openTestCold && a.chatView.IsRestored()
			})
			if a.chatView.IsEmpty() {
				t.Fatal("the cold room went live without its rows")
			}
			requireNoLoad(t, loads)
		})
	}
}

func testEntryNotificationOrder(t *testing.T) {
	for _, order := range []string{"notification first", "callback first"} {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			gate := newFSMGate()
			r := newFSMRig(t, fsmSeedEvicted, gate.then(fsmResolve), nil)
			t.Cleanup(gate.open)
			r.enter()
			r.waitOpens(t, 1)
			var first *chatPinTarget
			if order == "callback first" {
				gate.open()
				waitUntil(t, r.app, "room landed", r.v.IsRestored)
				r.requirePin(t, "$ev12", -10)
				first = r.pin()
			}
			r.receive("$new", fsmT0.Add(time.Hour))
			if order == "notification first" {
				r.requireLoading(t, "store notification before OpenTimeline returned")
				gate.open()
				waitUntil(t, r.app, "room landed", r.v.IsRestored)
			}
			r.settle()
			r.requirePin(t, "$ev12", -10)
			if r.model().IndexByEventID("$new") < 0 {
				t.Fatal("the live room dropped the incoming message")
			}
			if first != nil && r.pin() != first {
				t.Fatal("a store notification positioned the live room again")
			}
			if n := r.opens.Load(); n != 1 {
				t.Fatalf("%d OpenTimeline calls, want 1", n)
			}
		})
	}
}

func testEntryIncomingWhileLoading(t *testing.T) {
	gate := newFSMGate()
	r := newFSMRig(t, fsmSeedEvicted, gate.then(fsmResolve), nil)
	t.Cleanup(gate.open)
	r.enter()
	r.waitOpens(t, 1)
	for i := range 3 {
		r.receive(id.EventID(fmt.Sprintf("$in%d", i)), fsmT0.Add(time.Hour+time.Duration(i)*time.Minute))
		r.app.Advance(0)
		r.requireLoading(t, fmt.Sprintf("incoming message %d", i))
	}
	gate.open()
	waitUntil(t, r.app, "room landed", r.v.IsRestored)
	// The tail moved, but the landing stays at the saved anchor.
	r.requirePin(t, "$ev12", -10)
	for i := range 3 {
		if r.model().IndexByEventID(id.EventID(fmt.Sprintf("$in%d", i))) < 0 {
			t.Fatalf("landed without incoming message %d", i)
		}
	}
}

func testEntryStaleResultAfterSwitch(t *testing.T) {
	gate := newFSMGate()
	var returned atomic.Bool
	r := newFSMRig(t, func(s *state.Store) {
		fsmSeedEvicted(s)
		fsmSeed(s, fsmOther, "oth", 5, true)
	}, func(_ context.Context, _ *state.Store, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
		if req.RoomID != fsmRoom {
			return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Err: mxmodel.ErrTimelineTargetNotRendered}
		}
		// Ignores cancellation: the result arrives late instead of failing.
		<-gate.ch
		defer returned.Store(true)
		return mxmodel.TimelineOpenResult{RoomID: fsmRoom, Branch: mxmodel.TimelineLandSavedAnchor, ResolvedEventID: "$ev3", ExactMatch: true, AnchorOffset: 9}
	}, nil)
	t.Cleanup(gate.open)
	r.enter()
	r.waitOpens(t, 1)
	r.a.selectedRoom.Set(fsmOther)
	r.enter()
	r.settle()
	if !r.v.IsRestored() || r.model().Source.RoomID != fsmOther {
		t.Fatalf("switch while loading: phase=%d room=%q, want %q live", r.phase(), r.model().Source.RoomID, fsmOther)
	}
	gate.open()
	waitUntil(t, r.app, "stale OpenTimeline returned", returned.Load)
	for range 8 {
		r.app.Advance(0)
		time.Sleep(time.Millisecond)
	}
	r.v.mu.Lock()
	room := r.v.roomID
	r.v.mu.Unlock()
	if room != fsmOther || r.model().Source.RoomID != fsmOther || !r.v.IsRestored() || r.pin() != nil {
		t.Fatalf("late result landed: room=%q rows of %q phase=%d pin=%+v", room, r.model().Source.RoomID, r.phase(), r.pin())
	}
	if n := r.opens.Load(); n != 1 {
		t.Fatalf("%d OpenTimeline calls, want 1", n)
	}
}

func testEntryUserMotion(t *testing.T) {
	t.Run("page scroll and drag while loading", func(t *testing.T) {
		t.Parallel()
		gate := newFSMGate()
		r := newFSMRig(t, fsmSeedEvicted, gate.then(fsmResolve), nil)
		t.Cleanup(gate.open)
		r.enter()
		r.waitOpens(t, 1)
		r.v.PageScroll(nil, -1)
		r.v.OnDragStart(fsmRoom)
		r.settle()
		r.v.OnDragEnd(fsmRoom, core.ScrollEvent{})
		r.settle()
		r.requireLoading(t, "after a page scroll and a drag")
		gate.open()
		waitUntil(t, r.app, "room landed", r.v.IsRestored)
		r.requirePin(t, "$ev12", -10)
		if n := r.opens.Load(); n != 1 {
			t.Fatalf("%d OpenTimeline calls, want 1", n)
		}
	})
	t.Run("drag while landing", func(t *testing.T) {
		t.Parallel()
		r := newFSMRig(t, func(s *state.Store) { fsmSeed(s, fsmRoom, "ram", 5, true) }, fsmNoOpen, nil)
		r.enter()
		if got := r.phase(); got != phaseLanding {
			t.Fatalf("premise: phase = %d, want phaseLanding", got)
		}
		// The list already has the pin; the user takes over from there.
		r.v.OnDragStart(fsmRoom)
		if !r.v.IsRestored() {
			t.Fatalf("phase = %d after a drag started, want phaseLive at once", r.phase())
		}
		r.v.OnDragEnd(fsmRoom, core.ScrollEvent{})
		r.settle()
		if !r.v.IsRestored() {
			t.Fatalf("phase = %d after the drag, want phaseLive", r.phase())
		}
		waitUntil(t, r.app, "background warm-up", func() bool { return r.warms.count(fsmRoom) == 1 })
	})
}

func testEntryInRoomJump(t *testing.T) {
	gate := newFSMGate()
	started := make(chan struct{}, 1)
	a, _, app := newFSMApp(t, 30, func(ctx context.Context, st *state.Store, req mxmodel.TimelineOpenRequest) mxmodel.TimelineOpenResult {
		if req.Kind != mxmodel.TimelineEntryEvent {
			return awaitHydrated(ctx, st, req)
		}
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-gate.ch:
		case <-ctx.Done():
			return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Err: ctx.Err()}
		}
		var session uint64
		st.WithLock(func(s *state.Store) {
			session = s.SetFocusedTimelineLocked(req.RoomID, req.PaneID, &state.FocusedTimeline{
				TargetEventID: req.TargetEventID, Messages: unreadTestMessages(req.RoomID, "old", fsmT0.Add(-48*time.Hour), 0, 20),
				HistoryStart: state.HistoryMore, HistoryEnd: state.HistoryMore,
			})
		})
		return mxmodel.TimelineOpenResult{RoomID: req.RoomID, Session: session, Branch: mxmodel.TimelineLandEvent, ResolvedEventID: req.TargetEventID, ExactMatch: true}
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Locale: "en-US", ReduceMotion: true}))
	t.Cleanup(gate.open)
	v := a.chatView
	frames := observeChatFrames(app, a)
	mark := len(*frames)
	rows := v.modelSig.GetUntracked().Len()

	v.JumpToMessage(fsmRoom, "$old5")
	select {
	case <-started:
	case <-time.After(uiWaitLimit):
		t.Fatal("the jump never asked OpenTimeline")
	}
	for range 4 {
		app.Advance(0)
	}
	if !v.IsRestored() || v.IsLoadingRoom() || v.modelSig.GetUntracked().Len() != rows || !app.Exists("id:message-row") || !v.IsJumpLoading() {
		t.Fatalf("during the jump: live=%v loading=%v rows=%d (want %d) jumpLoading=%v",
			v.IsRestored(), v.IsLoadingRoom(), v.modelSig.GetUntracked().Len(), rows, v.IsJumpLoading())
	}
	gate.open()
	waitUntil(t, app, "jump landed", func() bool { return v.modelSig.GetUntracked().IndexByEventID("$old5") >= 0 })
	if !v.IsFocused() {
		t.Fatal("the jump did not show the window around its target")
	}
	for i, f := range (*frames)[mark:] {
		if f.rows == 0 || f.phase != phaseLive || f.room != fsmRoom {
			t.Fatalf("frame %d of the jump = %+v, want the room's rows, live", i, f)
		}
	}
}

func TestRoomEntryFrameBudget(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		run  func(t *testing.T)
	}{
		{"hydrated switch commits in one batch", testFrameSingleBatchSwitch},
		{"mobile push holds non-urgent work for navSlideDuration", testPushGateHoldsWork},
		{"popping back arms no gate", testPushGatePop},
		{"reduced motion arms no gate", testPushGateReduceMotion},
		{"a drag ends the gate", testPushGateDrag},
		{"switching rooms ends the gate", testPushGateSwitch},
		{"idle overscan rows attach no animated style", testIdleRowsStayPaced},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.run(t)
		})
	}
}

func testFrameSingleBatchSwitch(t *testing.T) {
	a, _, app, loads := newRoomOpenTestApp(t)
	waitUntil(t, app, "open room live", a.chatView.IsRestored)
	frames := observeChatFrames(app, a)
	mark := len(*frames)
	pressSidebarRoom(app, "Ready")
	for range 4 {
		app.Advance(0)
	}
	after := (*frames)[mark:]
	if len(after) == 0 || after[0].room != openTestReady {
		t.Fatalf("frames after the switch = %+v, want the ready room's rows first", after)
	}
	for i, f := range after {
		if f.rows == 0 || f.room != openTestReady || f.phase == phaseLoading || f.phase == phaseEmpty {
			t.Fatalf("frame %d after the switch = %+v, want the ready room's rows", i, f)
		}
	}
	if last := after[len(after)-1]; last.phase != phaseLive {
		t.Fatalf("last frame = %+v, want phaseLive", last)
	}
	requireNoLoad(t, loads)
}

// startPushGateApp opens a phone layout on the room list, with Ready in
// memory.
func startPushGateApp(t *testing.T, reduceMotion bool) (*App, *state.Store, *nsgotest.App, *warmLog, *atomic.Int32) {
	t.Helper()
	env := mobileTestEnv()
	env.ReduceMotion = reduceMotion
	a, st, app, _ := newRoomOpenTestAppWith(t, nsgotest.Size(390, 844), nsgotest.Environment(env))
	warms := &warmLog{}
	loadingServiceFor(a).WarmRoomBackgroundFn = warms.record
	pages := &atomic.Int32{}
	a.chatView.SetOnLoadMoreAtStart(func(rid id.RoomID) {
		if rid == openTestReady {
			pages.Add(1)
		}
	})
	return a, st, app, warms, pages
}

func pushReadyRoom(t *testing.T, a *App, app *nsgotest.App) {
	t.Helper()
	pressSidebarRoom(app, "Ready")
	waitUntil(t, app, "ready room live", func() bool {
		return a.selectedRoom.Get() == openTestReady && a.chatView.IsRestored()
	})
}

func testPushGateHoldsWork(t *testing.T) {
	a, st, app, warms, pages := startPushGateApp(t, false)
	v := a.chatView
	pushReadyRoom(t, a, app)
	if !a.chatTransitioning() {
		t.Fatal("the push into the conversation armed no gate")
	}
	const incoming = id.EventID("$ready-incoming")
	rows := v.modelSig.GetUntracked().Len()
	st.WithLock(func(s *state.Store) {
		s.Timelines[openTestReady] = append(s.Timelines[openTestReady], &state.Message{
			EventID: incoming, RoomID: openTestReady, Sender: "@alice:example.org", SenderName: "Alice",
			Body: "incoming", Timestamp: time.Unix(1_700_000_100, 0),
		})
		s.TimelineRev[openTestReady]++
	})
	a.NotifyStateChanged()
	app.Advance(0)
	if m := v.modelSig.GetUntracked(); m.Len() != rows || m.IndexByEventID(incoming) >= 0 {
		t.Fatal("an incoming message was spliced in during the push")
	}
	if warmStarted(v) || warms.count(openTestReady) != 0 {
		t.Fatal("the background warm-up started during the push")
	}
	if n := pages.Load(); n != 0 {
		t.Fatalf("paged %d times during the push, want 0", n)
	}

	app.Advance(navSlideDuration)
	if a.chatTransitioning() {
		t.Fatal("the gate outlived navSlideDuration")
	}
	if v.modelSig.GetUntracked().IndexByEventID(incoming) < 0 {
		t.Fatal("the held store update was not flushed when the gate ended")
	}
	if !warmStarted(v) {
		t.Fatal("the background warm-up did not start when the gate ended")
	}
	waitUntil(t, app, "background warm-up", func() bool { return warms.count(openTestReady) == 1 })
	if n := pages.Load(); n != 1 {
		t.Fatalf("paged %d times when the gate ended, want 1", n)
	}
}

func testPushGatePop(t *testing.T) {
	a, _, app, _, _ := startPushGateApp(t, false)
	pushReadyRoom(t, a, app)
	app.Advance(navSlideDuration)
	if a.chatTransitioning() {
		t.Fatal("premise: the gate ended")
	}
	a.activePane.Set(paneRooms)
	app.Advance(0)
	if a.chatTransitioning() {
		t.Fatal("popping back to the room list armed the gate")
	}
	a.activePane.Set(paneChat)
	app.Advance(0)
	if !a.chatTransitioning() {
		t.Fatal("pushing into the conversation again armed no gate")
	}
}

func testPushGateReduceMotion(t *testing.T) {
	a, _, app, warms, _ := startPushGateApp(t, true)
	pushReadyRoom(t, a, app)
	if a.chatTransitioning() {
		t.Fatal("reduced motion slides nothing in but armed the gate")
	}
	waitUntil(t, app, "background warm-up", func() bool { return warms.count(openTestReady) == 1 })
}

func testPushGateDrag(t *testing.T) {
	a, _, app, warms, pages := startPushGateApp(t, false)
	pushReadyRoom(t, a, app)
	if !a.chatTransitioning() {
		t.Fatal("premise: the push armed the gate")
	}
	a.chatView.OnDragStart(openTestReady)
	if a.chatTransitioning() {
		t.Fatal("a drag did not end the gate")
	}
	waitUntil(t, app, "background warm-up", func() bool { return warms.count(openTestReady) == 1 })
	a.chatView.OnDragEnd(openTestReady, core.ScrollEvent{})
	app.Advance(0)
	if n := pages.Load(); n != 1 {
		t.Fatalf("paged %d times after the drag ended the gate, want 1", n)
	}
}

func testPushGateSwitch(t *testing.T) {
	a, _, app, warms, _ := startPushGateApp(t, false)
	pushReadyRoom(t, a, app)
	if !a.chatTransitioning() {
		t.Fatal("premise: the push armed the gate")
	}
	a.selectRoom(openTestOpen)
	if a.chatTransitioning() {
		t.Fatal("switching rooms did not end the gate")
	}
	waitUntil(t, app, "open room live", func() bool {
		return a.selectedRoom.Get() == openTestOpen && a.chatView.IsRestored()
	})
	if a.chatTransitioning() {
		t.Fatal("switching rooms inside the conversation armed the gate again")
	}
	waitUntil(t, app, "background warm-up", func() bool { return warms.count(openTestOpen) >= 1 })
}

func testIdleRowsStayPaced(t *testing.T) {
	const total = 200
	a, _, app := newFSMApp(t, total, nil, nsgotest.ViewPacing())
	app.Advance(time.Second)
	if a.chatView.rowsAnimatedStyle() != nil {
		t.Fatal("the timeline rows carry the jump slide style at rest")
	}
	mounted := app.QueryMounted("id:message-row")
	if len(mounted) == 0 || len(mounted) >= total {
		t.Fatalf("%d message rows mounted for %d messages, want a window of them", len(mounted), total)
	}
	for _, sel := range []string{"id:message-row", "id:message-row-content"} {
		for _, row := range app.QueryMounted(sel) {
			if row.Animated.Set != 0 {
				t.Fatalf("idle %s %v has animated properties %+v bound", sel, row.ID, row.Animated)
			}
		}
	}
	for _, sel := range []string{"id:message-swipe-reply-indicator", "id:message-swipe-react-indicator"} {
		if n := len(app.QueryMounted(sel)); n != 0 {
			t.Fatalf("%d %s mounted on idle rows", n, sel)
		}
	}
}
