// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"image"
	"time"
)

type VideoPresentationKind uint8

// Higher-priority presentations come first.
const (
	VideoPresentationStage VideoPresentationKind = iota
	VideoPresentationDock
	VideoPresentationPiP
	VideoPresentationThumbnail
)

type VideoDemand struct {
	Visible             bool
	MaxWidth, MaxHeight int
	Kind                VideoPresentationKind
}

// VideoWatch belongs to a call instance and follows the logical stream across
// track replacements. A remount can take over the same consumer ID safely.
type VideoWatch struct {
	call             *call
	stream, consumer string
	demand           VideoDemand
	changed          chan struct{}
}

func (c *Controller) WatchVideo(instanceID uint64, stream, consumer string, demand VideoDemand) *VideoWatch {
	k := c.current()
	if k == nil || k.instanceID != instanceID || stream == "" || consumer == "" {
		return nil
	}
	w := &VideoWatch{call: k, stream: stream, consumer: consumer, demand: demand, changed: make(chan struct{}, 1)}
	k.video.Lock()
	defer k.video.Unlock()
	if k.video.watchers == nil {
		k.video.watchers = make(map[string]map[string]*VideoWatch)
	}
	if k.video.watchers[stream] == nil {
		k.video.watchers[stream] = make(map[string]*VideoWatch)
	}
	k.video.watchers[stream][consumer] = w
	k.refreshVideoDemandLocked(stream)
	return w
}

func (w *VideoWatch) Changed() <-chan struct{} { return w.changed }

func (w *VideoWatch) notify() {
	select {
	case w.changed <- struct{}{}:
	default:
	}
}

func (w *VideoWatch) Frame() *image.RGBA {
	v := &w.call.video
	v.Lock()
	defer v.Unlock()
	if w.demand.Visible && v.watchers[w.stream][w.consumer] == w {
		for _, f := range v.feeds {
			if f.ID == w.stream {
				return f.frame
			}
		}
	}
	return nil
}

func (w *VideoWatch) SetDemand(d VideoDemand) {
	k := w.call
	if k.ctl.current() != k {
		return
	}
	k.video.Lock()
	defer k.video.Unlock()
	if k.video.watchers[w.stream][w.consumer] != w || w.demand == d {
		return
	}
	w.demand = d
	k.refreshVideoDemandLocked(w.stream)
	w.notify()
}

func (w *VideoWatch) Close() {
	k := w.call
	k.video.Lock()
	defer k.video.Unlock()
	consumers := k.video.watchers[w.stream]
	if consumers[w.consumer] != w {
		return
	}
	delete(consumers, w.consumer)
	if len(consumers) == 0 {
		delete(k.video.watchers, w.stream)
	}
	k.refreshVideoDemandLocked(w.stream)
}

// VideoDemand reports visible consumers, excluding any decoder handoff grace.
func (c *Controller) VideoDemand(instanceID uint64, stream string) (VideoDemand, int) {
	k := c.current()
	if k == nil || k.instanceID != instanceID {
		return VideoDemand{}, 0
	}
	k.video.Lock()
	defer k.video.Unlock()
	return k.video.demandLocked(stream)
}

func (v *videoFeeds) demandLocked(stream string) (VideoDemand, int) {
	var total VideoDemand
	n := 0
	for _, w := range v.watchers[stream] {
		d := w.demand
		if !d.Visible {
			continue
		}
		if !total.Visible || d.Kind < total.Kind {
			total.Kind = d.Kind
		}
		total.Visible = true
		total.MaxWidth = max(total.MaxWidth, d.MaxWidth)
		total.MaxHeight = max(total.MaxHeight, d.MaxHeight)
		n++
	}
	return total, n
}

func (k *call) refreshVideoDemandLocked(stream string) {
	for _, v := range k.video.feeds {
		if v.ID == stream {
			k.updateVideoDemandLocked(v)
			return
		}
	}
}

func (k *call) updateVideoDemandLocked(v *videoFeed) {
	d, _ := k.video.demandLocked(v.ID)
	if v.Muted {
		d = VideoDemand{}
	}
	// Keep both the decoder and mesh subscription warm across short handoffs.
	if !d.Visible && !v.Muted && v.track != nil && v.demand.Load() != nil {
		if v.idle == nil {
			grace := k.video.grace
			if grace == 0 {
				grace = 750 * time.Millisecond
			}
			var timer *time.Timer
			timer = time.AfterFunc(grace, func() {
				k.video.Lock()
				defer k.video.Unlock()
				if v.idle == timer {
					v.idle = nil
					v.applyDemandLocked(nil)
				}
			})
			v.idle = timer
		}
		return
	}
	v.stopIdleLocked()
	if d.Visible {
		v.applyDemandLocked(&d)
	} else {
		v.applyDemandLocked(nil)
	}
}

func (v *videoFeed) stopIdleLocked() {
	if v.idle != nil {
		v.idle.Stop()
		v.idle = nil
	}
}

func (v *videoFeed) applyDemandLocked(d *VideoDemand) {
	old := v.demand.Load()
	if old == d || old != nil && d != nil && *old == *d {
		return
	}
	v.demand.Store(d)
	if d == nil {
		v.frame = nil
	}
	if v.onDemand != nil {
		v.onDemand()
	}
	if (old == nil) != (d == nil) && v.wake != nil {
		select {
		case v.wake <- struct{}{}:
		default:
		}
	}
}
