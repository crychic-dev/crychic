// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"strings"
	"testing"

	"maunium.net/go/mautrix/event"
)

func TestBuildTextContent(t *testing.T) {
	// Formatted Markdown produces org.matrix.custom.html + raw body.
	md := BuildTextContentFull("**bold** and `code`", true, nil, nil)
	if md.MsgType != event.MsgText {
		t.Fatalf("MsgType = %q, want %q", md.MsgType, event.MsgText)
	}
	if md.Body != "**bold** and `code`" {
		t.Fatalf("Body = %q", md.Body)
	}
	if md.Format != event.FormatHTML {
		t.Fatalf("Format = %q, want %q", md.Format, event.FormatHTML)
	}
	if !strings.Contains(md.FormattedBody, "<strong>bold</strong>") || !strings.Contains(md.FormattedBody, "<code>code</code>") {
		t.Fatalf("unexpected FormattedBody = %q", md.FormattedBody)
	}

	// Send without format (Ctrl+Enter) sends raw plain text only.
	raw := BuildTextContentFull("**bold** and `code`", false, nil, nil)
	if raw.Format != "" || raw.FormattedBody != "" {
		t.Fatalf("expected unformatted payload when formatted=false, got Format=%q FormattedBody=%q", raw.Format, raw.FormattedBody)
	}
	if raw.Body != "**bold** and `code`" {
		t.Fatalf("Body = %q", raw.Body)
	}

	// Plain text without Markdown syntax stays unformatted even when formatted=true.
	plain := BuildTextContentFull("hello world", true, nil, nil)
	if plain.Format != "" || plain.FormattedBody != "" {
		t.Fatalf("expected plain text to stay unformatted, got Format=%q FormattedBody=%q", plain.Format, plain.FormattedBody)
	}

	// Raw HTML in user input is not interpreted (allowHTML=false).
	htmlIn := BuildTextContentFull("<script>alert(1)</script>", true, nil, nil)
	if strings.Contains(htmlIn.FormattedBody, "<script>") {
		t.Fatalf("raw HTML should not pass through unescaped: %q", htmlIn.FormattedBody)
	}

	math := BuildTextContentFull(`inline $\LaTeX$ and $e = mc^2$`, true, nil, nil)
	if math.Format != event.FormatHTML {
		t.Fatalf("math Format = %q, want HTML", math.Format)
	}
	for _, want := range []string{
		`<span data-mx-maths="\LaTeX"><code>\LaTeX</code></span>`,
		`<span data-mx-maths="e = mc^2"><code>e = mc^2</code></span>`,
	} {
		if !strings.Contains(math.FormattedBody, want) {
			t.Errorf("FormattedBody = %q, want %q", math.FormattedBody, want)
		}
	}
}
