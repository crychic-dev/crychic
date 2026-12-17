// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"maunium.net/go/mautrix/event"

	"crychic/internal/state"
)

func TestParseMathRewritesMathSpans(t *testing.T) {
	source := `<span data-mx-maths="\LaTeX"><code>\LaTeX</code></span> is <span data-mx-maths="\great"><code>\great</code></span> and <span data-mx-maths="e = mc^2"><code>e = mc^2</code></span>`
	want := []textview.Block{textview.Paragraph{Content: []textview.Inline{
		textview.Math{TeX: `\LaTeX`},
		textview.Text{Text: " is "},
		textview.Math{TeX: `\great`},
		textview.Text{Text: " and "},
		textview.Math{TeX: `e = mc^2`},
	}}}
	doc := textview.ParseHTML(source)
	parseMath(&doc)
	if got := doc.Blocks; !reflect.DeepEqual(got, want) {
		t.Fatalf("blocks = %#v, want %#v", got, want)
	}
}

func TestParseMathKeepsFallbackAndRecurses(t *testing.T) {
	source := `<strong><span data-mx-maths="y"><code>y</code></span></strong>` +
		` <span data-mx-maths=""><code>empty</code></span>` +
		` <code><span data-mx-maths="x^2">x^2</span></code>`
	want := []textview.Block{textview.Paragraph{Content: []textview.Inline{
		textview.Strong{Content: []textview.Inline{textview.Math{TeX: "y"}}},
		textview.Text{Text: " "},
		textview.Span{Content: []textview.Inline{textview.Code{Code: "empty"}}, Attributes: map[string]string{"data-mx-maths": ""}},
		textview.Text{Text: " "},
		textview.Code{Code: "x^2"},
	}}}
	doc := textview.ParseHTML(source)
	parseMath(&doc)
	if got := doc.Blocks; !reflect.DeepEqual(got, want) {
		t.Fatalf("blocks = %#v, want %#v", got, want)
	}
}

func TestMessageMathRendersWithUntie(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	_, app := newUserPillTimelineApp(t, &state.Message{
		EventID:       "$math",
		Sender:        "@alice:example.org",
		SenderName:    "Alice",
		Timestamp:     t0,
		MsgType:       string(event.MsgText),
		Body:          `$\LaTeX$ is $\great$ and $e = mc^2$`,
		FormattedBody: `<span data-mx-maths="\LaTeX"><code>\LaTeX</code></span> is <span data-mx-maths="\great"><code>\great</code></span> and <span data-mx-maths="e = mc^2"><code>e = mc^2</code></span>`,
	})

	app.WaitUntil(10*time.Second, func() bool {
		canvases := app.Query("id:message-math")
		if len(canvases) != 3 {
			return false
		}
		for _, canvas := range canvases {
			if len(canvas.Ops) == 0 {
				return false
			}
		}
		return true
	})
	canvases := app.Query("id:message-math")
	if len(canvases) != 3 {
		t.Fatalf("got %d math canvases, want 3", len(canvases))
	}
	for _, canvas := range canvases {
		if canvas.Frame.Size.Width <= 0 || canvas.Frame.Size.Height <= 0 {
			t.Errorf("math canvas has empty size %v", canvas.Frame.Size)
		}
		if len(canvas.Ops) == 0 {
			t.Error("math canvas recorded no drawing operations")
		}
	}
}

func TestDisplayMathRendersWithUntie(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	_, app := newUserPillTimelineApp(t, &state.Message{
		EventID:       "$display-math",
		Sender:        "@alice:example.org",
		SenderName:    "Alice",
		Timestamp:     t0,
		MsgType:       string(event.MsgText),
		Body:          `\int_0^1 x\,dx`,
		FormattedBody: `<math display="block"><annotation encoding="application/x-tex">\int_0^1 x\,dx</annotation></math>`,
	})

	app.WaitUntil(10*time.Second, func() bool {
		canvas := app.Find("id:message-math")
		return canvas != nil && len(canvas.Ops) > 0
	})
	canvas := app.Find("id:message-math")
	if canvas == nil {
		t.Fatal("display math did not render a canvas")
	}
	if canvas.Frame.Size.Width <= 0 || canvas.Frame.Size.Height <= 0 {
		t.Fatalf("display math canvas has empty size %v", canvas.Frame.Size)
	}
	if len(canvas.Ops) == 0 {
		t.Fatal("display math canvas recorded no drawing operations")
	}
}
