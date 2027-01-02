// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package rtc

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/nsgo/camera"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/screencapture"
	"github.com/rs/zerolog"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/mediacodec/opus"
	"crychic/internal/state"
)

func captureTestCall(t *testing.T) (*nsgotest.App, *call) {
	var scope *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { scope = cx; return core.View{} })
	app.SetCameraDevices(camera.Device{ID: "front", Default: true})
	ctx, cancel := context.WithCancel(t.Context())
	c := NewController(zerolog.Nop())
	k := &call{cx: scope, ctx: ctx, cancel: cancel, membership: unannounced{}, session: &mxmodel.JoinedCall{MemberID: "a"}, ctl: c}
	c.call = k
	c.st.Phase = state.CallConnected
	t.Cleanup(cancel)
	return app, k
}
func TestPreviewOnlyWhenVisible(t *testing.T) {
	for _, kind := range []state.CallStreamKind{state.CallStreamCamera, state.CallStreamScreen} {
		c := NewController(zerolog.Nop())
		k := &call{ctl: c, ctx: t.Context()}
		c.call = k
		v := &videoFeed{CallStream: state.CallStream{Kind: kind, MemberID: "alice"}}
		k.addVideo(v)
		raw := newBGRAFrame(make([]byte, 320*180*4), 320, 180, 320*4)
		checkHidden := func() {
			t.Helper()
			if n := testing.AllocsPerRun(10, func() { k.showPreview(v, raw) }); n != 0 || v.frame != nil {
				t.Fatalf("hidden %v preview: %v allocations, frame present=%v", kind, n, v.frame != nil)
			}
		}
		checkHidden()
		watch := c.WatchVideo(k.instanceID, v.ID, "stage", VideoDemand{Visible: true})
		k.showPreview(v, raw)
		if frame := watch.Frame(); frame == nil || frame.Bounds().Dx() != 320 {
			t.Fatalf("missing first %v preview frame", kind)
		}
		watch.SetDemand(VideoDemand{})
		checkHidden()
		watch.Close()
	}
}

func TestScreenCaptureOptions(t *testing.T) {
	app, k := captureTestCall(t)
	opts := VideoOptions{Height: 360, FPS: 30, Audio: true}
	failed := func() { t.Error("screen capture failed") }
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamScreen, opts, failed)
	app.Settle()
	if picked, ok := app.ScreenCapturePickOptions(); !ok || picked.FPS != 30 || !picked.Audio || !picked.ExcludeSelf {
		t.Fatalf("picker options: %+v", picked)
	}
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamScreen, opts, failed)
	waitFor(t, "screen release", func() bool { app.Settle(); return !k.ctl.State().ScreenPending })
}

func TestScreenAudioFailureKeepsSharing(t *testing.T) {
	for _, duringSetup := range []bool{true, false} {
		name := "publishing"
		if duringSetup {
			name = "setup"
		}
		t.Run(name, func(t *testing.T) {
			app, k := captureTestCall(t)
			app.SetScreenCaptureAudioSupported(true)
			k.mesh = newMeshTestPeer(t, &meshNet{meshes: map[string]*mesh{}}, "alice").m
			var failures atomic.Int32
			var failed atomic.Bool
			k.ctl.OnChange(func(st state.ActiveCall) {
				isFailed := st.ScreenAudio == state.CallScreenAudioFailed
				if !failed.Swap(isFailed) && isFailed {
					failures.Add(1)
				}
			})
			k.ctl.ToggleVideo(k.instanceID, state.CallStreamScreen, VideoOptions{Height: 360, FPS: 30, Audio: true}, func() {
				t.Error("audio failure reported as video failure")
			})
			app.Settle()
			picked, ok := app.ScreenCapturePickOptions()
			if !ok || !picked.Audio || picked.OnAudioError == nil {
				t.Fatal("screen capture has no audio error handler")
			}
			fail := func() { picked.OnAudioError(errors.New("screen audio unavailable")) }
			if duringSetup {
				fail()
			}
			const w, h = 320, 180
			app.EmitScreenFrame(screencapture.Frame{Pixels: make([]byte, w*h*4), Width: w, Height: h, Stride: w * 4})
			waitFor(t, "published screen video", func() bool { return k.ctl.State().HasVideoStreams() })
			if k.ctl.State().ScreenAudio == state.CallScreenAudioActive {
				t.Fatal("system audio marked active before the first sample")
			}
			audio := screencapture.AudioFrame{SampleRate: opus.SampleRate, Channels: 2, Samples: make([]float32, 2*opus.FrameSize)}
			app.EmitScreenAudio(audio)
			if !duringSetup && k.ctl.State().ScreenAudio != state.CallScreenAudioActive {
				t.Fatal("published system audio not marked active")
			}
			fail()
			fail()
			app.EmitScreenAudio(audio)
			app.Settle()
			st := k.ctl.State()
			if !app.ScreenCapturing() || !st.ScreenSharing || !st.HasVideoStreams() || st.ScreenAudio != state.CallScreenAudioFailed {
				t.Fatalf("state after audio failure: %+v", st)
			}
			if got := failures.Load(); got != 1 {
				t.Fatalf("audio failures = %d, want 1", got)
			}
			k.ctl.StopVideo(k.instanceID, state.CallStreamScreen)
			waitFor(t, "screen release", func() bool { app.Settle(); return !k.ctl.State().ScreenSharing })
			if k.ctl.State().ScreenAudio != state.CallScreenAudioOff {
				t.Fatal("stopped screen retained audio state")
			}
		})
	}
}

func TestScreenCaptureRestoreToken(t *testing.T) {
	app, k := captureTestCall(t)
	failed := func() { t.Error("screen capture failed") }
	for _, tt := range []struct {
		height, edge int
		want, next   string
	}{
		{1080, 1920, "", "first"},
		{0, 0, "first", "second"},
		{1080, 1920, "second", "third"},
	} {
		k.ctl.ToggleVideo(k.instanceID, state.CallStreamScreen, VideoOptions{Height: tt.height, FPS: 30}, failed)
		app.Settle()
		picked, ok := app.ScreenCapturePickOptions()
		if !ok || picked.MaxWidth != tt.edge || picked.MaxHeight != tt.edge || picked.FPS != 30 ||
			picked.Persist != screencapture.PersistApplication || picked.RestoreToken != tt.want || picked.OnRestoreToken == nil {
			t.Fatalf("height %d: picker options: %+v", tt.height, picked)
		}
		picked.OnRestoreToken(tt.next)
		k.ctl.StopVideo(k.instanceID, state.CallStreamScreen)
		waitFor(t, "screen release", func() bool { app.Settle(); return !k.ctl.State().ScreenPending })
	}
}

func TestStopScreenVideo(t *testing.T) {
	app, k := captureTestCall(t)
	idle := func() bool {
		app.Settle()
		st := k.ctl.State()
		return !st.ScreenSharing && !st.ScreenPending
	}
	k.ctl.StopVideo(k.instanceID, state.CallStreamScreen)
	if !idle() {
		t.Fatal("stopping an idle screen started capture")
	}
	if _, ok := app.ScreenCapturePickOptions(); ok {
		t.Fatal("stopping an idle screen opened the picker")
	}

	k.ctl.ToggleVideo(k.instanceID, state.CallStreamScreen, VideoOptions{Height: 360, FPS: 30}, func() {
		t.Error("unexpected screen capture error")
	})
	if idle() {
		t.Fatal("screen capture did not start")
	}
	k.ctl.StopVideo(k.instanceID+1, state.CallStreamScreen)
	k.ctl.SetMuted(k.instanceID+1, true)
	if idle() || k.ctl.State().Muted {
		t.Fatal("stale controls changed this call")
	}
	k.ctl.StopVideo(k.instanceID, state.CallStreamScreen)
	waitFor(t, "screen release", idle)
	k.ctl.StopVideo(k.instanceID, state.CallStreamScreen)
	if !idle() {
		t.Fatal("repeated stop restarted screen capture")
	}
}

func TestCaptureCancellation(t *testing.T) {
	app, k := captureTestCall(t)
	failed := func() { t.Error("unexpected capture error") }
	app.SetScreenCapturePickError(screencapture.ErrCancelled)
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamScreen, VideoOptions{Height: 720, FPS: 15}, failed)
	waitFor(t, "cancelled picker", func() bool { app.Settle(); return !k.ctl.State().ScreenPending })
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamCamera, VideoOptions{Device: "front", Height: 360, FPS: 30}, failed)
	app.Settle()
	if opts, ok := app.CameraOptions(); !ok || opts.Device != "front" || opts.Width != 640 || opts.Height != 360 || opts.FPS != 30 || opts.Format != camera.FormatNV12 {
		t.Fatalf("camera options: %+v", opts)
	}
	if !app.CameraStreaming() {
		t.Fatal("camera not started")
	}
	k.ctl.update(k, func(st *state.ActiveCall) { st.Phase = state.CallReconnecting })
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamCamera, VideoOptions{Device: "front", Height: 360, FPS: 30}, failed)
	waitFor(t, "camera release", func() bool { app.Settle(); return !app.CameraStreaming() && !k.ctl.State().CameraPending })
}

func TestCameraFrameAppliesRotationAndMirror(t *testing.T) {
	app, k := captureTestCall(t)
	failed := func() { t.Error("unexpected camera error") }
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamCamera, VideoOptions{Device: "front", Height: 360, FPS: 1}, failed)
	app.Settle()

	k.video.Lock()
	cap := k.video.local[state.CallStreamCamera]
	k.video.Unlock()
	if cap == nil {
		t.Fatal("camera capture not registered")
	}

	// 1. 4x2 NV12 frame rotated 90° clockwise -> 2x4 NV12 frame; Mirrored ignored.
	const w, h = 4, 2
	nvData := []byte{
		// Y (4x2): row 0 = 10..13, row 1 = 20..23
		10, 11, 12, 13,
		20, 21, 22, 23,
		// UV (2x1 pairs): (100,110) (120,130)
		100, 110, 120, 130,
	}
	app.EmitCameraFrame(camera.Frame{
		Format: camera.FormatNV12,
		Width:  w,
		Height: h,
		Stride: w,
		Planes: []camera.Plane{
			{Offset: 0, Stride: w, Rows: h},
			{Offset: w * h, Stride: w, Rows: h / 2},
		},
		Data:     nvData,
		Rotation: 90,
		Mirrored: true,
	})
	got := <-cap.frames
	if !got.isNV12() || got.nv12.Width != h || got.nv12.Height != w {
		t.Fatalf("rotated NV12 frame = %+v, want 2x4 NV12", got.nv12)
	}
	if got.nv12.Y[0] != 20 || got.nv12.Y[1] != 10 {
		t.Fatalf("rotated NV12 top row Y = %v, want [20 10]", got.nv12.Y[:2])
	}
	if got.nv12.UV[0] != 100 || got.nv12.UV[1] != 110 || got.nv12.UV[2] != 120 || got.nv12.UV[3] != 130 {
		t.Fatalf("rotated NV12 UV = %v, want [100 110 120 130]", got.nv12.UV)
	}

	// 2. 4x2 BGRA fallback frame also rotates 90° clockwise -> 2x4 BGRA frame.
	data := make([]byte, w*h*4)
	// BGRA: blue = (255, 0, 0, 255), red = (0, 0, 255, 255)
	data[0], data[3] = 255, 255
	data[w*4+2], data[w*4+3] = 255, 255

	app.EmitCameraFrame(camera.Frame{
		Format:   camera.FormatBGRA,
		Width:    w,
		Height:   h,
		Stride:   w * 4,
		Data:     data,
		Rotation: 90,
		Mirrored: true,
	})
	got = <-cap.frames
	if got.isNV12() || got.bgra.Width != h || got.bgra.Height != w {
		t.Fatalf("rotated BGRA frame size = %dx%d, want %dx%d", got.bgra.Width, got.bgra.Height, h, w)
	}
	if got.bgra.Pix[2] != 255 || got.bgra.Pix[4] != 255 {
		t.Fatalf("rotated BGRA top row = %v, want red at (0,0) and blue at (1,0)", got.bgra.Pix[:8])
	}

	k.ctl.StopVideo(k.instanceID, state.CallStreamCamera)
	waitFor(t, "camera release", func() bool { app.Settle(); return !app.CameraStreaming() && !k.ctl.State().CameraPending })
}

func TestSetCameraSwitchesActiveDevice(t *testing.T) {
	app, k := captureTestCall(t)
	app.SetCameraDevices(
		camera.Device{ID: "front", Name: "Front", Default: true},
		camera.Device{ID: "back", Name: "Back"},
		camera.Device{ID: "usb", Name: "USB"},
	)
	failed := func() { t.Error("unexpected camera error") }

	// Changing camera while camera is off must not start streaming.
	k.ctl.SetCamera(k.instanceID, VideoOptions{Device: "back", Height: 360, FPS: 30}, failed)
	app.Settle()
	if app.CameraStreaming() {
		t.Fatal("SetCamera started camera when it was off")
	}

	// Start camera on "front".
	front := VideoOptions{Device: "front", Height: 360, FPS: 30}
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamCamera, front, failed)
	app.Settle()
	if opts, ok := app.CameraOptions(); !ok || opts.Device != "front" || opts.Height != 360 || opts.FPS != 30 {
		t.Fatalf("initial camera options: %+v", opts)
	}
	k.video.Lock()
	firstCap := k.video.local[state.CallStreamCamera]
	k.video.Unlock()

	// Identical options are a no-op and keep the same capture.
	k.ctl.SetCamera(k.instanceID, front, failed)
	app.Settle()
	k.video.Lock()
	sameCap := k.video.local[state.CallStreamCamera]
	k.video.Unlock()
	if sameCap != firstCap {
		t.Fatal("SetCamera with identical options restarted capture")
	}

	// Rapidly switching front -> back -> usb settles cleanly on usb.
	k.ctl.SetCamera(k.instanceID, VideoOptions{Device: "back", Height: 720, FPS: 15}, failed)
	k.ctl.SetCamera(k.instanceID, VideoOptions{Device: "usb", Height: 720, FPS: 15}, failed)
	app.Settle()
	if !app.CameraStreaming() {
		t.Fatal("camera stopped after SetCamera")
	}
	if opts, ok := app.CameraOptions(); !ok || opts.Device != "usb" || opts.Width != 1280 || opts.Height != 720 || opts.FPS != 15 {
		t.Fatalf("switched camera options: %+v", opts)
	}
	k.video.Lock()
	activeCap := k.video.local[state.CallStreamCamera]
	k.video.Unlock()
	if activeCap == nil || activeCap == firstCap {
		t.Fatalf("active capture did not update after SetCamera")
	}

	// Wait for the previous capture's goroutine to finish and ensure it didn't clear activeCap.
	select {
	case <-firstCap.done:
	case <-t.Context().Done():
		t.Fatal("first capture did not exit")
	}
	k.video.Lock()
	stillActive := k.video.local[state.CallStreamCamera]
	k.video.Unlock()
	if stillActive != activeCap {
		t.Fatal("exiting capture cleared its replacement")
	}

	k.ctl.StopVideo(k.instanceID, state.CallStreamCamera)
	waitFor(t, "camera release", func() bool { app.Settle(); return !app.CameraStreaming() && !k.ctl.State().CameraPending })
}

func TestSetCameraSurvivesTransientMenuScopeDisposal(t *testing.T) {
	var (
		rootScope *core.Scope
		menuOpen  *core.Signal[bool]
		onPick    func()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rootScope = cx
		menuOpen = core.NewSignal(cx, false)
		return core.Show{
			When: menuOpen.Get,
			Then: func(*core.Scope) core.Node {
				return core.View{
					TestID:  "camera-menu-item",
					Style:   core.Style{Height: core.Pt(40)},
					OnPress: func(core.PressEvent) { onPick() },
				}
			},
		}
	})
	app.SetCameraDevices(
		camera.Device{ID: "front", Name: "Front", Default: true},
		camera.Device{ID: "back", Name: "Back"},
	)
	ctx, cancel := context.WithCancel(t.Context())
	c := NewController(zerolog.Nop())
	k := &call{cx: rootScope, ctx: ctx, cancel: cancel, membership: unannounced{}, session: &mxmodel.JoinedCall{MemberID: "a"}, ctl: c}
	c.call = k
	c.st.Phase = state.CallConnected
	t.Cleanup(cancel)

	failed := func() { t.Error("unexpected camera error") }
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamCamera, VideoOptions{Device: "front", Height: 360, FPS: 30}, failed)
	app.Settle()

	onPick = func() {
		k.ctl.SetCamera(k.instanceID, VideoOptions{Device: "back", Height: 360, FPS: 30}, failed)
		menuOpen.Set(false)
	}
	app.Post(func() { menuOpen.Set(true) })
	app.Settle()
	app.Press("id:camera-menu-item")
	app.Settle()

	if !app.CameraStreaming() {
		t.Fatal("camera stopped when transient menu scope was disposed")
	}
	if opts, ok := app.CameraOptions(); !ok || opts.Device != "back" {
		t.Fatalf("camera options after menu close = %+v, want back", opts)
	}

	k.ctl.StopVideo(k.instanceID, state.CallStreamCamera)
	waitFor(t, "camera release", func() bool { app.Settle(); return !app.CameraStreaming() && !k.ctl.State().CameraPending })
}

func TestCameraTemporaryInterruptionKeepsCaptureAlive(t *testing.T) {
	var rootScope *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rootScope = cx
		return core.View{}
	}, nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone}))
	app.SetCameraDevices(camera.Device{ID: "front", Name: "Front", Facing: camera.FacingFront, Default: true})

	ctx, cancel := context.WithCancel(t.Context())
	c := NewController(zerolog.Nop())
	k := &call{cx: rootScope, ctx: ctx, cancel: cancel, membership: unannounced{}, session: &mxmodel.JoinedCall{MemberID: "a"}, ctl: c}
	c.call = k
	c.st.Phase = state.CallConnected
	t.Cleanup(cancel)

	failed := func() { t.Error("temporary camera interruption triggered failure callback") }
	k.ctl.ToggleVideo(k.instanceID, state.CallStreamCamera, VideoOptions{Device: "front", Height: 360, FPS: 30}, failed)
	app.Settle()

	k.video.Lock()
	cap := k.video.local[state.CallStreamCamera]
	k.video.Unlock()
	if cap == nil {
		t.Fatal("camera capture not registered")
	}

	// Temporary interruption (e.g. entering PiP on iOS without multitasking camera)
	// keeps capture registered and does not trigger failure or stop the session.
	app.SetCameraInterrupted(true)
	if !app.CameraStreaming() || cap.ctx.Err() != nil {
		t.Fatalf("temporary interruption tore down capture: streaming=%v ctxErr=%v", app.CameraStreaming(), cap.ctx.Err())
	}

	// Resuming clears interruption and forces a fresh keyframe for remote peers.
	cap.force.Store(false)
	app.SetCameraInterrupted(false)
	if !app.CameraStreaming() || cap.ctx.Err() != nil {
		t.Fatalf("resume tore down capture: streaming=%v ctxErr=%v", app.CameraStreaming(), cap.ctx.Err())
	}
	if !cap.force.Load() {
		t.Fatal("resuming camera after temporary interruption did not force a keyframe")
	}

	k.ctl.StopVideo(k.instanceID, state.CallStreamCamera)
	waitFor(t, "camera release", func() bool { app.Settle(); return !app.CameraStreaming() && !k.ctl.State().CameraPending })
}
