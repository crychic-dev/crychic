// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"crychic/internal/matrix/mxlink"
	"crychic/internal/matrix/mxmodel"
)

const (
	// CautionDisguisedLink is a link whose text shows another site or
	// address than it opens, or whose site's name mixes scripts to look
	// like another.
	CautionDisguisedLink mxmodel.Caution = 1 << iota
	// CautionFakeMention is a link whose text shows another user or room
	// than it points to.
	CautionFakeMention
	// CautionExternalImage is an image from outside Matrix, which is not
	// loaded: loading it would tell its host who reads the message.
	CautionExternalImage
)

// Cautions returns the cautions of a message's formatted body.
func Cautions(formattedBody string) mxmodel.Caution {
	if formattedBody == "" {
		return 0
	}
	nodes, err := html.ParseFragment(strings.NewReader(formattedBody),
		&html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"})
	if err != nil {
		return 0
	}
	var c mxmodel.Caution
	for _, n := range nodes {
		c |= cautionsOf(n)
	}
	return c
}

// cautionsOf returns the cautions of n and what it holds.
func cautionsOf(n *html.Node) mxmodel.Caution {
	if n.Type != html.ElementNode {
		return 0
	}
	var c mxmodel.Caution
	switch n.DataAtom {
	case atom.Img:
		if src := strings.TrimSpace(attrOf(n, "src")); src != "" && !strings.HasPrefix(src, "mxc://") {
			c |= CautionExternalImage
		}
	case atom.A:
		text := nodeText(n)
		href := mxmodel.CompleteLinkURL(attrOf(n, "href"))
		if link, ok := mxlink.Parse(href); ok {
			if FakeMention(text, link) {
				c |= CautionFakeMention
			}
		} else if mxmodel.DisguisedLink(text, href) {
			c |= CautionDisguisedLink
		}
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		c |= cautionsOf(ch)
	}
	return c
}

func attrOf(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// FakeMention reports whether a link to link shows another user or room
// as its text: a Matrix ID, alias or link that is not its target's. Text
// that is a name, as clients write mentions, is not one.
func FakeMention(text string, link mxlink.Link) bool {
	text = strings.TrimSpace(text)
	shown := text
	if l, ok := mxlink.Parse(text); ok {
		shown = string(l.User)
		if shown == "" {
			shown = l.Room
		}
	} else if !looksLikeMatrixID(text) {
		return false
	}
	target := string(link.User)
	if target == "" {
		target = link.Room
	}
	return !strings.EqualFold(shown, target)
}

// looksLikeMatrixID reports text written as a user ID, room alias or
// room ID with its server: @name:server, #alias:server, !id:server.
func looksLikeMatrixID(s string) bool {
	if len(s) < 4 || !strings.ContainsRune("@#!", rune(s[0])) {
		return false
	}
	local, server, ok := strings.Cut(s[1:], ":")
	return ok && local != "" && server != "" && !strings.ContainsFunc(s, unicode.IsSpace)
}
