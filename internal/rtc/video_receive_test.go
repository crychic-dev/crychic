// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"image"
	"testing"

	"github.com/pion/webrtc/v4"
	"github.com/rs/zerolog"

	"crychic/internal/state"
)

func TestSFUUnmuteBeforeFirstVideoFrame(t *testing.T) {
	c := NewController(zerolog.Nop())
	k := &call{ctl: c, ctx: t.Context()}
	c.call = k
	track := &webrtc.TrackRemote{}
	v := &videoFeed{track: track, conn: &sfuConn{}, CallStream: state.CallStream{Muted: true}}
	k.video.Lock()
	k.registerVideoLocked(v)
	k.video.Unlock()
	k.events().muteVideo(track, false)
	if c.State().HasVideoStreams() {
		t.Fatal("unmuting exposed an unidentified receiver")
	}
	v.MemberID = "alice"
	k.addVideo(v)
	if !c.State().HasVideoStreams() {
		t.Fatal("unmuted track missing before its first frame")
	}
	watch := c.WatchVideo(k.instanceID, v.ID, "stage", VideoDemand{Visible: true})
	defer watch.Close()
	frame := image.NewRGBA(image.Rect(0, 0, 16, 16))
	k.showFrame(v, frame)
	if watch.Frame() != frame {
		t.Fatal("watcher missed the first frame")
	}
	k.events().muteVideo(track, true)
	k.showFrame(v, frame)
	if watch.Frame() != nil || c.State().HasVideoStreams() {
		t.Fatal("muted track retained a visible frame")
	}
}
