// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"

	"crychic/internal/locales"
	"crychic/internal/state"
)

func TestFormatForwardedEmotePreview(t *testing.T) {
	en, zh := locales.In("en"), locales.In("zh-Hans")
	p := state.MessagePreview{Kind: state.PreviewEmote, SenderName: "Bob", EmoteActorName: "Alice", Text: "waves", Forwarded: true}
	if sender, text := MessagePreview(en, p); sender != "Bob" || text != "* Alice waves" {
		t.Fatalf("preview = %q %q, want the forwarder and the original actor", sender, text)
	}
	p.EmoteActorName = ""
	if sender, text := MessagePreview(en, p); sender != "Bob" || text != "* Sender waves" {
		t.Fatalf("preview = %q %q, want the generic actor", sender, text)
	}
	if _, text := MessagePreview(zh, p); text != "* 发送者 waves" {
		t.Fatalf("zh preview = %q", text)
	}
	p.SenderName, p.SenderSelf = "", true
	if sender, _ := MessagePreview(en, p); sender != en.PreviewYou() {
		t.Fatalf("own forward preview sender = %q, want You", sender)
	}
}
