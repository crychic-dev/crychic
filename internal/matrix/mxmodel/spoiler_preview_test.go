// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"
	"testing"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

func TestBuildMessagePreviewMasksSpoilers(t *testing.T) {
	token := state.PreviewSpoilerToken
	const formatted = `<p>before <span data-mx-spoiler="plot"><b>secret</b></span> after</p>`
	const body = "before secret after"
	self := id.UserID("@me:x.org")
	for _, tc := range []struct {
		name    string
		msgType event.MessageType
		want    state.PreviewKind
	}{
		{"text", event.MsgText, state.PreviewText},
		{"emote", event.MsgEmote, state.PreviewEmote},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &state.Message{
				Sender:        "@alice:x.org",
				SenderName:    "Alice",
				MsgType:       string(tc.msgType),
				Body:          body,
				FormattedBody: formatted,
			}
			p := BuildMessagePreview(m, self, false)
			if p.Kind != tc.want {
				t.Fatalf("preview = %+v", p)
			}
			if tc.want == state.PreviewText && p.SenderName != "Alice" {
				t.Fatalf("text preview sender = %q, want Alice", p.SenderName)
			}
			if tc.want == state.PreviewEmote && p.EmoteActorName != "Alice" {
				t.Fatalf("emote preview actor = %q, want Alice", p.EmoteActorName)
			}
			if p.Text != "before "+token+" after" || strings.Contains(p.Text, "secret") {
				t.Fatalf("preview text = %q, want masked spoiler", p.Text)
			}
		})
	}
}
