// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// These tests pin the core.List behaviour chatView builds on. A failure
// after an nsgo upgrade means the chat timeline's assumptions need review.

const (
	listContractRowH     = core.Points(50)
	listContractViewport = core.Points(400)
)

type listContract struct {
	app      *nsgotest.App
	cx       *core.Scope
	ref      core.Ref
	keys     *core.Signal[[]string]
	follow   *core.Signal[bool]
	counts   []int
	scrolls  []core.ScrollEvent
	viewable []core.ViewableItems
}

func listContractKeys(prefix string, from, to int) []string {
	keys := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		keys = append(keys, fmt.Sprintf("%s-%d", prefix, i))
	}
	return keys
}

// startListContract mounts a list of fixed 50pt rows in a 400pt viewport.
// chat configures it as the chat timeline: aligned to its end, following
// it while FollowEnd allows.
func startListContract(t *testing.T, keys []string, chat bool) *listContract {
	t.Helper()
	h := &listContract{}
	key := func(i int) string {
		k := h.keys.Get()
		if i < 0 || i >= len(k) {
			return ""
		}
		return k[i]
	}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.cx = cx
		h.keys = core.NewSignalFunc(cx, keys, slices.Equal)
		h.follow = core.NewSignal(cx, true)
		list := core.List{
			TestID:        "list",
			Ref:           &h.ref,
			Style:         core.Style{Height: core.Pt(listContractViewport)},
			EstimatedSize: listContractRowH,
			Count: func() int {
				n := len(h.keys.Get())
				h.counts = append(h.counts, n)
				return n
			},
			Key: func(i int) any { return key(i) },
			Row: func(_ *core.Scope, r core.ListRow) core.Node {
				return core.View{
					TestIDFunc: func() string { return "row-" + key(r.Index()) },
					Style:      core.Style{Height: core.Pt(listContractRowH)},
				}
			},
			OnScroll:              func(ev core.ScrollEvent) { h.scrolls = append(h.scrolls, ev) },
			OnViewableItemsChange: func(vi core.ViewableItems) { h.viewable = append(h.viewable, vi) },
		}
		if chat {
			list.Alignment = core.ListAlignEnd
			list.MaintainVisibleContentPosition = &core.VisibleContentPosition{AutoscrollToBottomThreshold: chatAtBottomThreshold}
			list.AnimateFollowEnd = true
			list.FollowEnd = h.follow.Get
		}
		return list
	}, nsgotest.Size(320, listContractViewport))
	return h
}

func (h *listContract) list() *nsgotest.View { return h.app.Find("id:list") }

// toEnd is how far the viewport ends above the content's end.
func (h *listContract) toEnd() core.Points {
	l := h.list()
	return l.Content.Height - listContractViewport - l.Offset.Y
}

func (h *listContract) append(keys ...string) {
	h.keys.Set(slices.Concat(h.keys.GetUntracked(), keys))
	h.app.Settle()
}

func (h *listContract) rowTop(t *testing.T, key string) core.Points {
	t.Helper()
	list := h.list()
	row := h.app.Find("id:row-" + key).Parent
	y := row.Frame.Origin.Y
	for p := row.Parent; p != nil && p != list; p = p.Parent {
		y += p.Frame.Origin.Y
	}
	return y - list.Offset.Y
}

// chatView switches rooms by replacing every row and pinning the landing
// in one batch.
func TestNsgoListSingleBatchDisjointSwapAndPin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		index      int
		viewPos    float32
		viewOffset core.Points
		wantY      core.Points
		wantPos    core.ListPosition
	}{
		{"row at the start", 70, 0, 0, 3500, core.ListPosition{Index: 70}},
		{"saved anchor offset", 70, 0, -14, 3514, core.ListPosition{Index: 70, Offset: 14}},
		{"row at the end", 70, 1, 0, 3150, core.ListPosition{Index: 63}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := startListContract(t, listContractKeys("a", 0, 100), false)
			h.app.ScrollTo("id:list", core.Point{Y: 1000})
			h.app.Settle()
			h.counts = nil
			h.app.Post(func() {
				h.cx.Batch(func() {
					h.keys.Set(listContractKeys("b", 0, 100))
					h.ref.ScrollToIndexAt(tc.index, tc.viewPos, tc.viewOffset, false)
				})
			})
			h.app.Settle()
			if len(h.counts) == 0 || slices.Contains(h.counts, 0) {
				t.Fatalf("Count during the swap = %v, want the new rows only", h.counts)
			}
			if got := h.list().Offset.Y; got != tc.wantY {
				t.Fatalf("offset = %v, want %v", got, tc.wantY)
			}
			if pos, ok := h.ref.ListPosition(); !ok || pos != tc.wantPos {
				t.Fatalf("ListPosition = %+v, %v, want %+v", pos, ok, tc.wantPos)
			}
			if len(h.app.QueryMounted(fmt.Sprintf("id:row-b-%d", tc.index))) == 0 {
				t.Fatalf("row b-%d not mounted at the pin", tc.index)
			}
			if len(h.app.QueryMounted("id:row-a-20")) != 0 {
				t.Fatal("a row of the replaced dataset is still mounted")
			}
		})
	}
}

// chatView.OnScroll drops Stale reports and treats Programmatic ones as
// its own pins, never as user scrolling.
func TestNsgoListStaleScrollAfterProgrammaticScroll(t *testing.T) {
	t.Parallel()
	h := startListContract(t, listContractKeys("a", 0, 100), false)
	h.app.ScrollTo("id:list", core.Point{Y: 500})
	h.app.Settle()
	if n := len(h.scrolls); n == 0 || h.scrolls[n-1].Stale || h.scrolls[n-1].Programmatic || h.scrolls[n-1].Offset.Y != 500 {
		t.Fatalf("user scroll reports = %+v, want a current, user report at 500", h.scrolls)
	}
	for _, step := range []struct {
		name string
		cmd  func()
		want core.Points
	}{
		{"ScrollToIndexAt", func() { h.ref.ScrollToIndexAt(60, 0, 0, false) }, 60 * listContractRowH},
		{"ScrollToEnd", func() { h.ref.ScrollToEnd(false) }, 100*listContractRowH - listContractViewport},
	} {
		applied, from := h.list().Applied, h.list().Offset.Y
		h.scrolls = nil
		h.app.Post(step.cmd)
		h.app.Settle()
		list := h.list()
		if list.Applied <= applied || list.Offset.Y != step.want {
			t.Fatalf("%s: applied %d -> %d, offset %v, want a new scroll to %v", step.name, applied, list.Applied, list.Offset.Y, step.want)
		}
		landed := false
		for _, ev := range h.scrolls {
			if ev.Stale {
				continue
			}
			if ev.Offset.Y != step.want || !ev.Programmatic {
				t.Fatalf("%s from %v: current report %+v, want only programmatic reports at %v", step.name, from, ev, step.want)
			}
			landed = true
		}
		if !landed {
			t.Fatalf("%s: no current report at %v among %+v", step.name, step.want, h.scrolls)
		}
	}
	h.scrolls = nil
	h.app.ScrollTo("id:list", core.Point{Y: 1000})
	h.app.Settle()
	if n := len(h.scrolls); n == 0 || h.scrolls[n-1].Stale || h.scrolls[n-1].Programmatic || h.scrolls[n-1].Offset.Y != 1000 {
		t.Fatalf("user scroll after commands = %+v, want a current, user report at 1000", h.scrolls)
	}
}

// chatView.resetRoomStateLocked keeps the viewable range across a room
// switch because core.List reports viewability by index only.
func TestNsgoListSameIndexRangeViewableContract(t *testing.T) {
	t.Parallel()
	h := startListContract(t, listContractKeys("a", 0, 5), false)
	h.app.Settle()
	if len(h.viewable) != 1 || len(h.viewable[0].Viewable) != 5 || h.viewable[0].Viewable[0].Index != 0 || h.viewable[0].Viewable[4].Index != 4 {
		t.Fatalf("first report = %+v, want rows 0 to 4", h.viewable)
	}
	pos, ok := h.ref.ListPosition()
	if !ok {
		t.Fatal("no ListPosition with rows")
	}

	h.keys.Set(listContractKeys("b", 0, 5))
	h.app.Settle()
	h.app.Advance(100 * time.Millisecond)
	if len(h.app.QueryMounted("id:row-b-0")) == 0 {
		t.Fatal("the swapped rows are not mounted")
	}
	if len(h.viewable) != 1 {
		t.Fatalf("a swap with the same viewable index range reported %+v; chatView relies on no report", h.viewable[1:])
	}
	if got, ok := h.ref.ListPosition(); !ok || got != pos {
		t.Fatalf("ListPosition after the swap = %+v, %v, want %+v", got, ok, pos)
	}

	// A change of the range reports.
	h.keys.Set(listContractKeys("c", 0, 3))
	h.app.Settle()
	if len(h.viewable) != 2 {
		t.Fatalf("reports after shrinking to 3 rows = %+v, want one more", h.viewable)
	}
	got := h.viewable[1]
	if len(got.Viewable) != 3 || got.Viewable[0].Index != 0 || got.Viewable[2].Index != 2 {
		t.Fatalf("viewable after shrinking = %+v, want rows 0 to 2", got.Viewable)
	}
	gone := map[int]bool{}
	for _, tok := range got.Changed {
		if !tok.IsViewable {
			gone[tok.Index] = true
		}
	}
	if !gone[3] || !gone[4] || len(gone) != 2 {
		t.Fatalf("changed after shrinking = %+v, want rows 3 and 4 no longer viewable", got.Changed)
	}
}

// The chat timeline follows new messages at its end and keeps the rows a
// reader looks at in place while older history loads above them.
func TestNsgoListAlignEndFollowAndPrependAnchor(t *testing.T) {
	t.Parallel()
	h := startListContract(t, listContractKeys("a", 0, 20), true)
	if d := h.toEnd(); d != 0 {
		t.Fatalf("opened %v above its end", d)
	}
	h.append("a-20")
	if d := h.toEnd(); d != 0 {
		t.Fatalf("an appended row left the viewport %v above the end", d)
	}

	h.follow.Set(false)
	y := h.list().Offset.Y
	h.append("a-21")
	if got := h.list().Offset.Y; got != y {
		t.Fatalf("followed the end while FollowEnd was false: offset %v -> %v", y, got)
	}
	h.follow.Set(true)
	h.app.ScrollTo("id:list", core.Point{Y: h.list().Content.Height - listContractViewport})
	h.app.Settle()
	h.append("a-22")
	if d := h.toEnd(); d != 0 {
		t.Fatalf("FollowEnd again, an appended row left the viewport %v above the end", d)
	}

	h.app.ScrollTo("id:list", core.Point{Y: 300})
	h.app.Settle()
	top := h.rowTop(t, "a-8")
	h.keys.Set(slices.Concat(listContractKeys("p", 0, 8), h.keys.GetUntracked()))
	h.app.Settle()
	if got := h.rowTop(t, "a-8"); got != top {
		t.Fatalf("prepending 8 rows moved row a-8 from %v to %v", top, got)
	}
	if got := h.list().Offset.Y; got != 300+8*listContractRowH {
		t.Fatalf("offset after prepending = %v, want %v", got, 300+8*listContractRowH)
	}
	h.append("a-23")
	if got := h.rowTop(t, "a-8"); got != top {
		t.Fatalf("an appended row moved row a-8 from %v to %v while scrolled away", top, got)
	}
}
