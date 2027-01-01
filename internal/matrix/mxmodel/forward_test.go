// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"slices"
	"testing"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

func TestForwardVia(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		m    *state.Message
		want []string
	}{
		{"not a forward", &state.Message{Sender: "@bob:b.org"}, nil},
		{"no room", &state.Message{Sender: "@bob:b.org", Forward: &state.Forward{Sender: "@alice:a.org"}}, nil},
		{"all servers", &state.Message{Sender: "@bob:b.org", Forward: &state.Forward{RoomID: "!r:r.org", Sender: "@alice:a.org"}}, []string{"r.org", "a.org", "b.org"}},
		{"v12 room, deduped", &state.Message{Sender: "@bob:a.org", Forward: &state.Forward{RoomID: "!opaque", Sender: "@alice:a.org"}}, []string{"a.org"}},
	} {
		if got := ForwardVia(tc.m); !slices.Equal(got, tc.want) {
			t.Errorf("%s: via = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestBuildMessagePreviewForwardedEmote(t *testing.T) {
	t.Parallel()
	self := id.UserID("@me:x.org")
	m := &state.Message{
		Sender: "@bob:x.org", SenderName: "Bob", MsgType: string(event.MsgEmote), Body: "waves",
		Forward: &state.Forward{Sender: "@alice:x.org", SenderName: "Alice"},
	}
	p := BuildMessagePreview(m, self, false)
	if p.Kind != state.PreviewEmote || !p.Forwarded || p.SenderName != "Bob" || p.EmoteActorName != "Alice" || p.Text != "waves" {
		t.Fatalf("preview = %+v, want Bob's forward of Alice's emote", p)
	}
	m.Forward.SenderName = ""
	if p := BuildMessagePreview(m, self, false); p.EmoteActorName != "alice" {
		t.Fatalf("actor without a name = %q, want the localpart", p.EmoteActorName)
	}
	m.Forward.Sender = ""
	if p := BuildMessagePreview(m, self, true); p.EmoteActorName != "" || p.SenderName != "" || !p.Forwarded {
		t.Fatalf("DM preview without sender = %+v, want no actor and no sender", p)
	}
	m.Sender = self
	if p := BuildMessagePreview(m, self, false); !p.SenderSelf {
		t.Fatalf("own forward preview = %+v, want SenderSelf", p)
	}
	m.Forward = nil
	m.Sender = "@bob:x.org"
	if p := BuildMessagePreview(m, self, false); p.Forwarded || p.SenderName != "" || p.EmoteActorName != "Bob" {
		t.Fatalf("own emote preview = %+v, want Bob as the actor", p)
	}
}
