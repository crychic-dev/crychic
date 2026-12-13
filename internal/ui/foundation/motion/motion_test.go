// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package motion

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMotionRetargetAndReduce(t *testing.T) {
	for _, tc := range []struct {
		kind time.Duration
		ms   int
	}{{Press, 90}, {Selection, 140}, {Expand, 180}, {Navigation, 220}, {Overlay, 150}} {
		normal := Fill(false, tc.kind)
		if normal.Duration != time.Duration(tc.ms)*time.Millisecond || normal.Properties != core.TransitionBackground || Fill(true, tc.kind).Duration != 0 {
			t.Fatalf("invalid fill transition %+v", normal)
		}
	}
	var active, reduced, mounted *core.Signal[bool]
	var position func() float64
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, false)
		reduced = core.NewSignal(cx, false)
		mounted = core.NewSignal(cx, true)
		return core.Show{When: mounted.Get, Then: func(cx *core.Scope) core.Node {
			position = Progress(cx, reduced.Get, Navigation, active.Get)
			return core.View{StyleFunc: func() core.Style {
				return core.Style{Transform: core.Transform{TranslateX: core.Points(position() * 100)}}
			}}
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux}))
	active.Set(true)
	app.Advance(66 * time.Millisecond)
	mid := position()
	if !(mid > 0 && mid < 1) {
		t.Fatalf("did not interpolate: %v", mid)
	}
	active.Set(false)
	if position() != mid {
		t.Fatal("reversal jumped")
	}
	app.Advance(33 * time.Millisecond)
	if v := position(); !(v > 0 && v < mid) {
		t.Fatalf("did not reverse from %v: %v", mid, v)
	}
	reduced.Set(true)
	app.Advance(0)
	if position() != 0 {
		t.Fatal("did not settle on reduction")
	}
	active.Set(true)
	app.Advance(time.Second)
	if position() != 1 {
		t.Fatal("stale callback or delayed feedback")
	}
	reduced.Set(false)
	active.Set(false)
	app.Advance(time.Second)
	if position() != 0 {
		t.Fatal("motion did not resume")
	}
	active.Set(true)
	app.Advance(60 * time.Millisecond)
	mounted.Set(false)
	app.Advance(0)
	detached := position()
	app.Advance(time.Second)
	if position() != detached {
		t.Fatal("disposed animation still running")
	}
}

func TestOpeningInterrupted(t *testing.T) {
	var visible, reduce *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		visible = core.NewSignal(cx, true)
		reduce = core.NewSignal(cx, false)
		enter := Opening(cx, reduce.Get, visible.Get)
		return core.View{TestID: "popup", Style: core.Style{Width: core.Pt(240), Height: core.Pt(120)},
			StyleFunc: func() core.Style { return core.Style{Animation: enter()} }}
	})
	check := func(want bool) {
		t.Helper()
		app.Advance(0)
		a := app.Find("id:popup").Style.Animation
		if a.Active() != want || want && (a.Duration != 150*time.Millisecond || a.Iterations != 1) {
			t.Fatalf("opening active=%t, want %t (%v)", a.Active(), want, a.Duration)
		}
	}
	check(true)
	reduce.Set(true)
	check(false)
	reduce.Set(false)
	check(false)
	visible.Set(false)
	check(false)
	visible.Set(true)
	check(true)
}
