// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxrich

import "testing"

func TestQuoteDraftPrependsPlainBlockquote(t *testing.T) {
	d := QuoteDraft("first *literal*\nsecond", Draft{})
	if !d.IsRich() {
		t.Fatal("QuoteDraft returned a Markdown draft")
	}
	doc := d.Doc
	if doc.ChildCount() != 2 || doc.Child(0).Type.Name != "blockquote" || doc.Child(1).Type.Name != "paragraph" || doc.Child(1).ChildCount() != 0 {
		t.Fatalf("quote draft blocks = %d, want blockquote and empty paragraph", doc.ChildCount())
	}
	quote := doc.Child(0)
	if quote.ChildCount() != 2 || quote.Child(0).TextContent() != "first *literal*" || quote.Child(1).TextContent() != "second" {
		t.Fatalf("quote content = %q / %q", quote.Child(0).TextContent(), quote.Child(1).TextContent())
	}
	if got := d.EncodeMatrix(EncodeOptions{}).Body; got != "> first *literal*\n>\n> second" {
		t.Fatalf("encoded quote body = %q", got)
	}
}

func TestQuoteDraftKeepsExistingDraft(t *testing.T) {
	quoted := QuoteDraft("quoted", MarkdownDraft("draft"))
	if got := quoted.EncodeMatrix(EncodeOptions{}).Body; got != "> quoted\n\ndraft" {
		t.Fatalf("quote over markdown draft = %q", got)
	}
	existing, err := DecodeMarkdown(MessageSchema(), "**bold**")
	if err != nil {
		t.Fatal(err)
	}
	rich := QuoteDraft("quoted", RichDraft(existing))
	if got := rich.EncodeMatrix(EncodeOptions{}).Body; got != "> quoted\n\nbold" {
		t.Fatalf("quote over rich draft = %q", got)
	}
	if rich.Doc.ChildCount() != 2 || rich.Doc.Child(1).FirstChild().Marks == nil {
		t.Fatalf("quote over rich draft lost formatting")
	}
	empty := Draft{Markdown: "unchanged"}
	if got := QuoteDraft(" \n\t ", empty); got != empty {
		t.Fatal("blank selection changed the draft")
	}
}
