// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo-rich/formula"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
)

// parseMath rewrites math spans in doc into textview.Math nodes, recursively
// through blocks and inline formatting. Matrix HTML marks inline math with
// data-mx-maths on a span; textview keeps those data-* attributes.
func parseMath(doc *textview.Document) {
	*doc = mapDocumentInlines(*doc, parseMathInlines)
}

func parseMathInlines(inlines []textview.Inline) []textview.Inline {
	return mapInlineTree(inlines, parseMathInline)
}

func parseMathInline(in textview.Inline, recurse func([]textview.Inline) []textview.Inline) []textview.Inline {
	switch v := in.(type) {
	case textview.Span:
		if tex, ok := v.Attributes["data-mx-maths"]; ok && strings.TrimSpace(tex) != "" {
			return []textview.Inline{textview.Math{TeX: tex}}
		}
		v.Content = recurse(v.Content)
		return []textview.Inline{v}
	case textview.Spoiler:
		v.Content = recurse(v.Content)
		return []textview.Inline{v}
	case textview.Link:
		v.Content = recurse(v.Content)
		return []textview.Inline{v}
	case textview.Custom:
		if len(v.Content) > 0 {
			v.Content = recurse(v.Content)
		}
		return []textview.Inline{v}
	}
	return []textview.Inline{in}
}

// messageMathPlugin typesets formulas with nsgo-rich/formula.
func messageMathPlugin() textview.Plugin {
	return textview.Plugin{RenderMath: func(_ *core.Scope, m textview.Math) core.Node {
		return formula.View{Source: m.TeX, Display: m.Display, TestID: "message-math"}
	}}
}
