// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"
	"crychic/internal/state"
)

func TestCallEventFormattingAndSpans(t *testing.T) {
	kinds := []state.StatusKind{
		state.StatusCallVoiceInvite,
		state.StatusCallVideoInvite,
		state.StatusCallAnswered,
		state.StatusCallEnded,
		state.StatusCallMissed,
		state.StatusCallConnectionFailed,
		state.StatusCallBusy,
		state.StatusCallFailed,
		state.StatusCallRejected,
	}

	for _, lang := range []string{"en", "zh-Hans"} {
		msgs := locales.In(lang)
		for _, kind := range kinds {
			m := &state.Message{
				EventID:    "$c1",
				Sender:     "@alice:example.org",
				SenderName: "Alice",
				IsStatus:   true,
				StatusKind: kind,
			}
			plain := StatusPlainText(msgs, m)
			if !strings.Contains(plain, "Alice") {
				t.Fatalf("lang=%s kind=%v plain=%q missing actor name", lang, kind, plain)
			}
			spans := StatusSpans(msgs, m, core.Text{Content: "Alice"}, nil)
			if len(spans) == 0 {
				t.Fatalf("lang=%s kind=%v produced no spans", lang, kind)
			}
			attachments := 0
			for _, sp := range spans {
				if sp.Attachment != nil {
					attachments++
				}
			}
			if attachments != 1 {
				t.Fatalf("lang=%s kind=%v expected 1 clickable actor pill attachment in spans, got %d", lang, kind, attachments)
			}
		}
	}
}
