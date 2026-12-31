// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"testing"

	"github.com/tidwall/gjson"
	"maunium.net/go/mautrix/event"

	"crychic/internal/state"
)

func TestMediaSpoiler(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		content string
		want    state.MediaSpoiler
	}{
		{`{"m.spoiler":{"reason":"finale"},"info":{"xyz.amorgan.blurhash":"abcdef"}}`, state.MediaSpoiler{Marked: true, Reason: "finale", BlurHash: "abcdef"}},
		{`{"page.codeberg.everypizza.msc4193.spoiler":true,"page.codeberg.everypizza.msc4193.spoiler.reason":"ending"}`, state.MediaSpoiler{Marked: true, Reason: "ending"}},
		{`{"page.codeberg.everypizza.msc4193.spoiler":{},"info":{"thumbnail_info":{"blurhash":"abcdef"}}}`, state.MediaSpoiler{Marked: true, BlurHash: "abcdef"}},
		{`{"page.codeberg.everypizza.msc4193.spoiler":false}`, state.MediaSpoiler{}},
		{`{"m.spoiler":"false"}`, state.MediaSpoiler{}},
	} {
		if got := parseMedia(gjson.Parse(tc.content)).Spoiler; got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.content, got, tc.want)
		}
	}
	msg := &state.Message{MsgType: string(event.MsgImage), MediaMXC: "mxc://ex/hidden", MediaSpoiler: state.MediaSpoiler{Marked: true}}
	svc := &Service{}
	if _, n := state.PreviewThumbsFromMessage(msg); n != 0 || svc.notificationPicture("!r:ex", msg).MXC != "" {
		t.Fatal("hidden preview")
	}
	msg.MsgType = "dm.filament.gallery"
	msg.MediaSpoiler = state.MediaSpoiler{}
	msg.Gallery = []state.MediaItem{{Type: event.MsgImage, MXC: msg.MediaMXC, Spoiler: state.MediaSpoiler{Marked: true}}, {Type: event.MsgImage, MXC: "mxc://ex/visible"}}
	if thumbs, n := state.PreviewThumbsFromMessage(msg); n != 1 || thumbs[0].MXC != "mxc://ex/visible" || svc.notificationPicture("!r:ex", msg).MXC != "" {
		t.Fatal("gallery preview exposed a hidden item")
	}
}
