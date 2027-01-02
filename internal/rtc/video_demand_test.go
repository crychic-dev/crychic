// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"image"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/rs/zerolog"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

func TestVideoDemandInstanceAndConsumerOwnership(t *testing.T) {
	c := NewController(zerolog.Nop())
	const stream = "0:alice"
	c.call = &call{ctl: c, ctx: t.Context(), instanceID: 1}
	stage := VideoDemand{Visible: true, Kind: VideoPresentationStage, MaxWidth: 1920, MaxHeight: 1080}
	old := c.WatchVideo(1, stream, "stage", stage)
	c.call = &call{ctl: c, ctx: t.Context(), instanceID: 2}
	replaced := c.WatchVideo(2, stream, "stage", stage)
	watch := c.WatchVideo(2, stream, "stage", stage)
	defer watch.Close()
	if c.WatchVideo(1, stream, "stage", VideoDemand{}) != nil {
		t.Fatal("stale instance accepted")
	}
	for _, stale := range []*VideoWatch{old, replaced} {
		stale.SetDemand(VideoDemand{})
		stale.Close()
	}
	if got, n := c.VideoDemand(2, stream); got != stage || n != 1 {
		t.Fatalf("stale update changed demand: %+v (%d)", got, n)
	}
}

func TestVideoDemandHandoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := NewController(zerolog.Nop())
		k := &call{ctl: c, ctx: t.Context(), instanceID: 1}
		c.call = k
		v := &videoFeed{track: new(webrtc.TrackRemote), CallStream: state.CallStream{MemberID: "alice", Kind: state.CallStreamScreen}}
		k.video.Lock()
		k.registerVideoLocked(v)
		k.addVideoLocked(v)
		k.video.Unlock()
		if !c.State().HasVideoStreams() || v.demand.Load() != nil {
			t.Fatal("stream discovery required a decoder")
		}
		stage := c.WatchVideo(1, v.ID, "stage", VideoDemand{Visible: true, MaxWidth: 1920, MaxHeight: 1080})
		thumb := c.WatchVideo(1, v.ID, "thumbnail", VideoDemand{Visible: true, Kind: VideoPresentationThumbnail, MaxWidth: 320, MaxHeight: 1200})
		if d, n := c.VideoDemand(1, v.ID); n != 2 || !d.Visible || d.MaxWidth != 1920 || d.MaxHeight != 1200 || d.Kind != VideoPresentationStage {
			t.Fatalf("aggregate demand = %+v (%d)", d, n)
		}
		frame := image.NewRGBA(image.Rect(0, 0, 16, 16))
		k.showFrame(v, frame)
		if stage.Frame() != frame || thumb.Frame() != frame {
			t.Fatal("consumers did not share the snapshot")
		}
		<-v.wake
		thumb.Close()
		stage.Close()
		time.Sleep(500 * time.Millisecond)
		dock := c.WatchVideo(1, v.ID, "dock", VideoDemand{Visible: true, Kind: VideoPresentationDock})
		time.Sleep(time.Second)
		if dock.Frame() != frame || len(v.wake) != 0 {
			t.Fatal("brief handoff restarted the decoder")
		}
		dock.Close()
		time.Sleep(time.Second)
		synctest.Wait()
		if v.demand.Load() != nil || v.frame != nil || len(v.wake) != 1 || !c.State().HasVideoStreams() {
			t.Fatal("pause did not release pixels and preserve discovery")
		}
	})
}

func TestVideoDemandPendingSFU(t *testing.T) {
	c := NewController(zerolog.Nop())
	k := &call{ctl: c, ctx: t.Context(), membership: unannounced{}, session: &mxmodel.JoinedCall{}}
	c.call = k
	conn := &sfuConn{url: "wss://sfu.example.org"}
	v := &videoFeed{track: new(webrtc.TrackRemote), identity: "alice", conn: conn}
	k.video.Lock()
	k.registerVideoLocked(v)
	k.video.Unlock()
	k.members = map[string]mxmodel.CallMember{"alice": {MemberID: "alice", SFU: mxmodel.CallSFU{URL: conn.url}}}
	k.resolvePendingVideo()
	if c.State().HasVideoStreams() {
		t.Fatal("unconfirmed SFU appeared in streams")
	}
	k.conns = map[string]*sfuConn{conn.url: conn}
	k.resolvePendingVideo()
	if streams := c.State().Streams; len(streams) != 1 || streams[0].MemberID != "alice" || v.frame != nil {
		t.Fatalf("pending track not discovered before first frame: %+v", streams)
	}
}
