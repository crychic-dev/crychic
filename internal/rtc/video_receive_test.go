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
		t.Fatal("unmuting exposed the receiver before its first frame")
	}
	v.MemberID = "alice"
	k.addVideo(v)
	frame := image.NewRGBA(image.Rect(0, 0, 16, 16))
	k.showFrame(v, frame)
	if !c.State().HasVideoStreams() {
		t.Fatal("first frame after unmute was dropped")
	}
	read, release := c.WatchVideo(v.ID, make(chan struct{}, 1))
	defer release()
	if read() != frame {
		t.Fatal("watcher missed the first frame")
	}
	k.events().muteVideo(track, true)
	k.showFrame(v, frame)
	if read() != nil || c.State().HasVideoStreams() {
		t.Fatal("muted track retained a visible frame")
	}
}
