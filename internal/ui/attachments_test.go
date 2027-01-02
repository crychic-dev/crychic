// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/state"
)

func TestAttachmentIndex(t *testing.T) {
	t.Parallel()
	const room id.RoomID = "!room:example.org"
	st := state.NewStore()
	msg := &state.Message{
		RoomID: room, EventID: "$text", MsgType: string(event.MsgText),
		Body: "https://example.org/a https://example.org/b", LinkPreview: &state.LinkPreview{Title: "Before"},
	}
	album := &state.Message{RoomID: room, EventID: "$album", Gallery: []state.MediaItem{
		{Type: event.MsgImage, MXC: "mxc://example.org/same", Body: "first.png"},
		{Type: event.MsgFile, MXC: "mxc://example.org/file", Body: "file.pdf"},
		{Type: event.MsgImage, MXC: "mxc://example.org/same", Body: "last.png"},
	}}
	st.Timelines[room] = []*state.Message{album, nil, msg, {RoomID: room, EventID: "$redacted", IsRedacted: true, Gallery: album.Gallery}}
	src := attachmentSource{roomID: room, count: len(st.Timelines[room])}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := src.load(ctx, st); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled scan returned %v, %v", got, err)
	}
	data, err := src.load(t.Context(), st)
	if err != nil {
		t.Fatal(err)
	}
	st.WithLock(func(s *state.Store) {
		msg.LinkPreview.Title = "After"
		msg.EventID = "$replaced"
		album.Gallery[0].Body = "changed.png"
		s.TimelineRev[room]++
	})
	if len(data.links) != 2 || data.links[0].url != "https://example.org/a" || data.links[1].url != "https://example.org/b" {
		t.Fatalf("link order: %+v", data.links)
	}
	if data.links[0].parent.LinkPreview.Title != "Before" || data.links[1].parent.EventID != "$text" {
		t.Fatalf("links: %+v", data.links)
	}
	if len(data.media) != 2 || len(data.files) != 1 || data.media[0].message().Body != "first.png" || data.media[1].index != 2 {
		t.Fatalf("album order: %+v", data)
	}
	if data.media[0].key() == data.media[1].key() || data.files[0].parent.EventID != "$album" {
		t.Fatalf("album: %+v", data)
	}
	if got, err := src.load(t.Context(), st); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("stale scan returned %v, %v", got, err)
	}
}

type pendingAttachmentPreviews struct {
	stubURLPreviewService
	active atomic.Int32
}

func (p *pendingAttachmentPreviews) URLPreview(ctx context.Context, _ id.RoomID, _ string) (*state.LinkPreview, error) {
	p.calls.Add(1)
	p.active.Add(1)
	defer p.active.Add(-1)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAttachmentPaneLargeRoom(t *testing.T) {
	t.Parallel()
	const rid id.RoomID = "!links:example.org"
	const next id.RoomID = "!next:example.org"
	const count = 5000
	st := state.NewStore()
	for i := range count {
		st.Timelines[rid] = append(st.Timelines[rid], &state.Message{
			RoomID: rid, EventID: id.EventID(fmt.Sprintf("$link-%d", i)), Sender: "@alice:example.org", SenderName: "Alice",
			MsgType: string(event.MsgText), Body: fmt.Sprintf("https://example.org/%d", i),
		})
	}
	for i := range 512 {
		st.Timelines[rid] = append(st.Timelines[rid], &state.Message{
			RoomID: rid, EventID: id.EventID(fmt.Sprintf("$gallery-%d", i)), Sender: "@alice:example.org",
			Gallery: []state.MediaItem{
				{Type: event.MsgImage, MXC: "mxc://example.org/image", Body: fmt.Sprintf("image-%d.png", i)},
				{Type: event.MsgFile, MXC: "mxc://example.org/file", Body: fmt.Sprintf("file-%d.pdf", i)},
			},
		})
	}
	st.Timelines[next] = []*state.Message{{RoomID: next, EventID: "$next", Sender: "@bob:example.org", MsgType: string(event.MsgText), Body: "https://example.org/next"}}
	a := NewApp(config.Dirs{}, config.NewPrefsStore(nil, config.DefaultPreferences()), st)
	previews := &pendingAttachmentPreviews{}
	serviceFor(a).URLPreviewAPI = previews
	a.SetInitialRoom(rid)
	var open *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root := a.Root(cx).(core.View)
		open = core.NewSignal(cx, true)
		root.Children = []core.Node{core.Show{When: open.Get, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, Children: a.attachmentsPaneBody(cx, func() core.Points { return 96 })}
		}}}
		return root
	}, nsgotest.Size(350, 460), nsgotest.Environment(core.Environment{Locale: "en-US"}))
	waitUntil(t, app, "link count", func() bool { return app.Exists("text:Links (5000)") })
	checkMounted := func(selector string, max int) {
		t.Helper()
		mounted := len(app.QueryMounted(selector))
		t.Logf("%s: mounted %d", selector, mounted)
		if mounted == 0 || mounted > max {
			t.Fatalf("mounted %d %s in a 460pt pane", mounted, selector)
		}
	}
	checkMounted("label:View image", 64)
	app.Press("text:Files (512)")
	app.Advance(0)
	checkMounted("label:Download attachment", 32)
	requireTexts(t, app, "file-511.pdf")
	if previews.calls.Load() != 0 {
		t.Fatal("requested previews while Links was hidden")
	}
	app.Press("text:Links (5000)")
	app.Advance(0)
	checkMounted("id:attachment-link-card", 32)
	requireTexts(t, app, "https://example.org/4999")
	waitUntil(t, app, "preview requests", func() bool { return previews.active.Load() > 0 })
	app.ScrollTo("id:attachment-links", core.Point{Y: count * 100})
	app.Advance(0)
	requireTexts(t, app, "https://example.org/0")
	checkMounted("id:attachment-link-card", 32)
	if n := previews.calls.Load(); n > 64 {
		t.Fatalf("requested %d previews", n)
	}
	a.selectedRoom.Set(next)
	app.Advance(0)
	if app.Exists("text:https://example.org/0") || app.Exists("text:Links (5000)") {
		t.Fatal("room switch kept previous results")
	}
	waitUntil(t, app, "next room link", func() bool { return app.Exists("text:https://example.org/next") })
	waitUntil(t, app, "one preview in the new room", func() bool { return previews.active.Load() == 1 })
	app.Press("text:Media")
	waitUntil(t, app, "preview cancellation", func() bool { return previews.active.Load() == 0 })
	app.Press("text:Links (1)")
	waitUntil(t, app, "preview after reopening Links", func() bool { return previews.active.Load() == 1 })
	open.Set(false)
	waitUntil(t, app, "pane disposal", func() bool { return previews.active.Load() == 0 })
}
