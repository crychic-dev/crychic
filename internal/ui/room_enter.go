// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/ui/kit"
)

// roomEnterDuration is how long a newly opened room's header title and
// timeline take to fade in on split-pane layouts.
const roomEnterDuration = 180 * time.Millisecond

// roomEnterRise is how far below its place the timeline starts.
const roomEnterRise core.Points = 8

// roomEnterMotion fades in the room the chat pane switches to: the header
// title fades in as the room opens, and the timeline fades in as it rises
// roomEnterRise into place once the room lands, never over the empty
// timeline of a room still loading. The composer stays put, so typing can
// start at once. Single-pane layouts slide the whole chat in instead, so they
// skip it, as does reduced motion.
type roomEnterMotion struct {
	title    *core.Motion
	timeline *core.Motion
}

func (a *App) newRoomEnterMotion(cx *core.Scope) roomEnterMotion {
	m := roomEnterMotion{title: core.NewMotion(cx, nil), timeline: core.NewMotion(cx, nil)}
	timing := core.KeyframeTiming{Duration: roomEnterDuration, Easing: core.BezierEasing(kit.SnappyCurve)}
	rise := func() float64 { return float64(kit.Pt(cx, roomEnterRise)) }
	prev := core.Untracked(cx, a.selectedRoom.Get)
	var titleRun, timelineRun *core.AnimationRun
	stop := func(run **core.AnimationRun) {
		if *run != nil {
			(*run).Stop()
			*run = nil
		}
	}
	// held: the timeline waits hidden for the loading room to land.
	held := false
	// A run of the effect stops the animations the last one started, so follow
	// only whether the room loads, not every phase of its entry.
	loadingRoom := core.NewMemo(cx, a.chatView.IsLoadingRoom)
	cx.Effect(func() {
		rid := a.selectedRoom.Get()
		loading := loadingRoom.Get()
		cx.Untrack(func() {
			changed := rid != prev
			prev = rid
			if rid == "" || a.isSinglePane() {
				stop(&titleRun)
				stop(&timelineRun)
				held = false
				m.title.Value(core.MotionOpacity).Set(1)
				m.timeline.Value(core.MotionOpacity).Set(1)
				m.timeline.Value(core.MotionTranslateY).Set(0)
				return
			}
			if changed {
				stop(&titleRun)
				titleRun = m.title.Play(core.MotionSpec{
					Tracks: []core.MotionTrack{{Channel: core.MotionOpacity, Stops: core.Stops(0, 1)}},
					Timing: timing,
				}, nil)
			}
			switch {
			case loading && (changed || !held):
				stop(&timelineRun)
				held = true
				m.timeline.Value(core.MotionOpacity).Set(0)
				m.timeline.Value(core.MotionTranslateY).Set(rise())
			case !loading && (changed || held):
				stop(&timelineRun)
				held = false
				timelineRun = m.timeline.Play(core.MotionSpec{
					Tracks: []core.MotionTrack{
						{Channel: core.MotionOpacity, Stops: core.Stops(0, 1)},
						{Channel: core.MotionTranslateY, Stops: core.Stops(rise(), 0)},
					},
					Timing: timing,
				}, nil)
			}
		})
	})
	return m
}

// titleStyle is the animated style of the header's title.
func (m roomEnterMotion) titleStyle() *core.AnimatedStyle {
	if m.title == nil {
		return nil
	}
	return &core.AnimatedStyle{Opacity: m.title.Value(core.MotionOpacity)}
}

// timelineStyle is the animated style of the timeline's scroll view.
func (m roomEnterMotion) timelineStyle() *core.AnimatedStyle {
	if m.timeline == nil {
		return nil
	}
	return m.timeline.Style()
}
