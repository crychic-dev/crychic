// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"

	"maunium.net/go/mautrix/event"

	"crychic/internal/mxrich"
)

func TestBuildRichTextContent(t *testing.T) {
	t.Parallel()
	sess, err := mxrich.NewSession(mxrich.Options{Profile: mxrich.ProfileMessage})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	const literal = `[link](https://example.org) 2 * 3 ~5 a < b C:\path (**raw**)`
	for _, r := range literal {
		sess.TypeText(string(r), nil)
	}

	got := BuildDraftContent(mxrich.RichDraft(sess.State().Doc), true, nil, nil)
	if got.Format != "" || got.FormattedBody != "" || got.Body != literal {
		t.Fatalf("literal rich AST formatted send = %+v, want plain %q", got, literal)
	}

	plain := BuildDraftContent(mxrich.RichDraft(sess.State().Doc), false, nil, nil)
	if plain.Format != "" || plain.FormattedBody != "" || plain.Body != literal {
		t.Fatalf("literal rich AST plain send = %+v, want plain %q", plain, literal)
	}

	// Rich marks unavailable in legacy Markdown-only escape mode (<u>, <details>) encode cleanly.
	doc, err := mxrich.DecodeMarkdown(mxrich.MessageSchema(), "<u>under</u> and **bold**")
	if err != nil {
		t.Fatalf("DecodeMarkdown: %v", err)
	}
	rich := BuildDraftContent(mxrich.RichDraft(doc), true, nil, nil)
	if rich.Format != event.FormatHTML || rich.FormattedBody != "<u>under</u> and <strong>bold</strong>" || rich.Body != "under and bold" {
		t.Fatalf("rich AST encoding = %+v", rich)
	}
}
