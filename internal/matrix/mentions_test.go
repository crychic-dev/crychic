// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"strings"
	"testing"

	"maunium.net/go/mautrix/event"

	"pingwink/internal/state"
)

func TestBuildTextContentWithMentions(t *testing.T) {
	members := []state.Member{
		{UserID: "@alice_1:example.org", DisplayName: "Alice"},
	}
	c := BuildTextContentFull("hey @alice_1:example.org, check this!", true, nil, members)
	if c.Format != event.FormatHTML {
		t.Fatalf("expected HTML format for mention, got %q", c.Format)
	}
	if !strings.Contains(c.FormattedBody, `<a href="https://matrix.to/#/@alice_1:example.org">Alice</a>`) {
		t.Fatalf("unexpected formatted body: %q", c.FormattedBody)
	}
	if c.Mentions == nil || len(c.Mentions.UserIDs) != 1 || c.Mentions.UserIDs[0] != "@alice_1:example.org" {
		t.Fatalf("expected m.mentions.user_ids to contain @alice_1:example.org, got %+v", c.Mentions)
	}

	// Emails and inline code must NOT trigger mentions.
	plain := BuildTextContentFull("email test@example.org or `@alice_1:example.org`", true, nil, members)
	if plain.Mentions != nil && len(plain.Mentions.UserIDs) > 0 {
		t.Fatalf("expected no mentions for email/code, got %+v", plain.Mentions)
	}
}

func TestSplitBareRoomAliasesAndMarkdown(t *testing.T) {
	c := BuildTextContentFull("See #general_chat:foo.bar and `#code:foo.bar`", true, nil, nil)
	if c.Format != event.FormatHTML {
		t.Fatalf("expected HTML format for room alias, got %q", c.Format)
	}
	if !strings.Contains(c.FormattedBody, `<a href="https://matrix.to/#/#general_chat:foo.bar">#general_chat:foo.bar</a>`) {
		t.Fatalf("unexpected formatted body: %q", c.FormattedBody)
	}
	if strings.Contains(c.FormattedBody, `https://matrix.to/#/#code:foo.bar`) {
		t.Fatalf("code span room alias must not be linkified: %q", c.FormattedBody)
	}
}
