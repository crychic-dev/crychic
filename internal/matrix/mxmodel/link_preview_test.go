// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"crychic/internal/mxrich"
	"testing"

	"maunium.net/go/mautrix/event"
)

func TestLinkPreviewFromEvent(t *testing.T) {
	t.Parallel()
	if got := LinkPreviewFromEvent(&event.LinkPreview{ImageURL: "mxc://a/b"}, "https://x"); got != nil {
		t.Fatalf("image-only preview = %+v, want nil", got)
	}
	got := LinkPreviewFromEvent(&event.LinkPreview{Title: " T ", SiteName: "S", ImageURL: "mxc://a/b", ImageWidth: 640, ImageHeight: 480}, "https://x")
	if got == nil || got.Title != "T" || got.URL != "https://x" || got.ImageWidth != 640 || got.ImageHeight != 480 {
		t.Fatalf("got %+v", got)
	}
}

func TestPreviewCandidateURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		msgType, body, want string
	}{
		{"m.text", "see https://example.org/a_(b).", "https://example.org/a_(b)"},
		{"m.text", "https://matrix.to/#/@a:b.c then http://example.org", "http://example.org"},
		{"m.notice", "no links here", ""},
		{"m.emote", "shares https://example.org", "https://example.org"},
		{"m.image", "https://example.org/x.png", ""},
	}
	for _, tt := range tests {
		if got := PreviewCandidateURL(tt.msgType, tt.body); got != tt.want {
			t.Errorf("previewCandidateURL(%q, %q) = %q, want %q", tt.msgType, tt.body, got, tt.want)
		}
	}
}

func TestLinkPreviewCandidateRichDraft(t *testing.T) {
	t.Parallel()
	s := mxrich.MessageSchema()
	tests := []struct {
		name string
		md   string
		want string
	}{
		{"markdown link mark", "[github](https://github.com)", "https://github.com"},
		{"scheme-less label link mark", "[github.com](https://github.com)", "https://github.com"},
		{"bare url in rich text", "see https://example.org/post", "https://example.org/post"},
		{"matrix permalink skipped before web link", "[Alice](https://matrix.to/#/@alice:example.org) [docs](https://example.org/docs)", "https://example.org/docs"},
		{"inline code skipped", "`https://example.org/code` then https://example.org/real", "https://example.org/real"},
		{"code block skipped", "```\nhttps://example.org/block\n```", ""},
		{"spoiler link skipped", "||[secret](https://example.org/secret)||", ""},
		{"mailto skipped", "[mail](mailto:hi@example.org)", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := mxrich.DecodeMarkdown(s, tt.md)
			if err != nil {
				t.Fatalf("DecodeMarkdown(%q): %v", tt.md, err)
			}
			if got := LinkPreviewCandidate(mxrich.RichDraft(doc)); got != tt.want {
				t.Fatalf("LinkPreviewCandidate(RichDraft(%q)) = %q, want %q", tt.md, got, tt.want)
			}
			if got := LinkPreviewCandidate(mxrich.MarkdownDraft(tt.md)); got != tt.want {
				t.Fatalf("LinkPreviewCandidate(MarkdownDraft(%q)) = %q, want %q", tt.md, got, tt.want)
			}
		})
	}
}
