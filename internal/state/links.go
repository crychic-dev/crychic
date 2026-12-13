// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package state

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"maunium.net/go/mautrix/id"
	"mvdan.cc/xurls/v2"
)

// MatrixLink identifies a user or a room, optionally a point in its history.
// Routing hints are not authorization to join or contact anyone.
type MatrixLink struct {
	User  id.UserID
	Room  string // #alias:server or !id, with or without a server part
	Event id.EventID
	Via   []string
}

var (
	userToken  = regexp.MustCompile(`^@[a-zA-Z0-9._=\-/+]+:[a-zA-Z0-9.-]+(?::[0-9]+)?`)
	aliasToken = regexp.MustCompile(`^#[a-zA-Z0-9._=\-/+]+:[a-zA-Z0-9.-]+(?::[0-9]+)?`)
	roomID     = regexp.MustCompile(`^![a-zA-Z0-9._=\-/+]+(?::[a-zA-Z0-9.-]+(?::[0-9]+)?)?$`)
	webToken   = func() *regexp.Regexp {
		re, err := xurls.StrictMatchingScheme(`\bhttps?://`)
		if err != nil {
			panic(err)
		}
		return re
	}()
)

func permalinkHost(u *url.URL) bool {
	switch strings.TrimRight(strings.ToLower(u.Hostname()), ".") {
	case "matrix.to", "link.sable.moe":
		return true
	}
	return false
}

func invalidLinkRune(r rune) bool {
	return unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\\'
}

func linkURL(raw string) *url.URL {
	if !utf8.ValidString(raw) || strings.IndexFunc(raw, invalidLinkRune) >= 0 {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return nil
	}
	if _, err := url.QueryUnescape(u.RawQuery); err != nil {
		return nil
	}
	if strings.HasSuffix(u.Host, ":") {
		return nil
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return nil
		}
	}
	return u
}

// IsWebLink excludes the entire permalink namespace, including malformed
// references. A failed Matrix parse must never fall through to a browser.
func IsWebLink(raw string) bool {
	u := linkURL(raw)
	return u != nil && (u.Scheme == "http" || u.Scheme == "https") && strings.Trim(u.Hostname(), ".") != "" && !permalinkHost(u)
}

// ParseMatrixLink accepts Matrix URIs and the two supported permalink hosts.
func ParseMatrixLink(raw string) (MatrixLink, bool) {
	u := linkURL(raw)
	if u == nil {
		return MatrixLink{}, false
	}
	var primary, event string
	var via []string
	switch {
	case u.Scheme == "matrix":
		if u.Host != "" {
			u.Opaque = strings.TrimPrefix(u.EscapedPath(), "/")
		}
		// ProcessMatrixURI uses URL.Query, which silently drops bad pairs.
		if _, err := url.ParseQuery(u.RawQuery); err != nil {
			return MatrixLink{}, false
		}
		uri, err := id.ProcessMatrixURI(u)
		if err != nil {
			return MatrixLink{}, false
		}
		primary, event, via = uri.PrimaryIdentifier(), string(uri.EventID()), uri.Via
		// mautrix ignores secondary descriptors except on roomid. Accept
		// historical alias-event pairs but never reinterpret a user as a room.
		if parts := strings.Split(u.Opaque, "/"); len(parts) == 4 && uri.Sigil2 == 0 {
			if uri.Sigil1 != '#' || (parts[2] != "e" && parts[2] != "event") {
				return MatrixLink{}, false
			}
			ev, err := url.PathUnescape(parts[3])
			if err != nil {
				return MatrixLink{}, false
			}
			event = "$" + ev
		}
	case (u.Scheme == "https" || u.Scheme == "http") && permalinkHost(u):
		if u.Path != "/" && u.Path != "" {
			return MatrixLink{}, false
		}
		// An encoded slash or question mark can be part of the ID itself.
		path, query, _ := strings.Cut(u.EscapedFragment(), "?")
		path, ok := strings.CutPrefix(path, "/")
		if !ok {
			return MatrixLink{}, false
		}
		first, second, more := strings.Cut(path, "/")
		var err error
		primary, err = url.PathUnescape(first)
		if err != nil {
			return MatrixLink{}, false
		}
		if more {
			if second == "" || strings.Contains(second, "/") {
				return MatrixLink{}, false
			}
			event, err = url.PathUnescape(second)
			if err != nil {
				return MatrixLink{}, false
			}
		}
		hints, err := url.ParseQuery(query)
		if err != nil {
			return MatrixLink{}, false
		}
		via = hints["via"]
	default:
		return MatrixLink{}, false
	}

	if len(primary) < 2 || len(primary) > 255 {
		return MatrixLink{}, false
	}
	link := MatrixLink{Via: via}
	for _, server := range via {
		if !id.ValidateServerName(server) {
			return MatrixLink{}, false
		}
	}
	if event != "" {
		if len(event) < 2 || len(event) > 255 || event[0] != '$' || !utf8.ValidString(event) || strings.IndexFunc(event, invalidLinkRune) >= 0 {
			return MatrixLink{}, false
		}
		link.Event = id.EventID(event)
	}
	switch {
	case event == "" && userToken.FindString(primary) == primary:
		link.User = id.UserID(primary)
	case aliasToken.FindString(primary) == primary, roomID.MatchString(primary):
		link.Room = primary
	default:
		return MatrixLink{}, false
	}
	return link, true
}

func referenceBoundary(text string, i int) bool {
	return i == 0 || strings.IndexByte(" \t\n\r([\"',;", text[i-1]) >= 0
}

// MentionAt returns the exact user or alias token for outbound Markdown.
// A comma or semicolon can precede an alias but does not opt into notifying a user.
func MentionAt(text string, i int) string {
	if i < 0 || i >= len(text) || !referenceBoundary(text, i) {
		return ""
	}
	var re *regexp.Regexp
	switch text[i] {
	case '#':
		re = aliasToken
	case '@':
		if i > 0 && (text[i-1] == ',' || text[i-1] == ';') {
			return ""
		}
		re = userToken
	default:
		return ""
	}
	token := strings.TrimRight(re.FindString(text[i:]), ".,;:!?)]")
	if len(token) < 4 || re.FindString(token) != token {
		return ""
	}
	return token
}

// MessageSegment retains the exact source text, including for links. With
// neither a Matrix destination nor Web set it is ordinary prose.
type MessageSegment struct {
	Text string
	MatrixLink
	Web bool
}

// SplitMessageLinks consumes whole URL candidates before considering their
// contents. Never infer a second destination from an invalid URL's fragment.
func SplitMessageLinks(text string) []MessageSegment {
	if !strings.Contains(text, ":") {
		return []MessageSegment{{Text: text}}
	}
	var out []MessageSegment
	urls := webToken.FindAllStringIndex(text, -1)
	start := 0
	for i := 0; i < len(text); {
		for len(urls) > 0 && urls[0][0] < i {
			urls = urls[1:]
		}
		var raw string
		var link MatrixLink
		var web bool
		switch {
		case len(urls) > 0 && urls[0][0] == i:
			raw = text[i:urls[0][1]]
			if IsWebLink(raw) {
				web = true
			} else {
				link, _ = ParseMatrixLink(raw)
			}
		case text[i] == '#':
			raw = MentionAt(text, i)
			if len(raw) <= 255 {
				link.Room = raw
			}
		case referenceBoundary(text, i) && len(text)-i >= 7 && strings.EqualFold(text[i:i+7], "matrix:"):
			raw = text[i:]
			if j := strings.IndexAny(raw, " \t\n\r<>\""); j >= 0 {
				raw = raw[:j]
			}
			raw = strings.TrimRight(raw, ".,;:!?)]")
			link, _ = ParseMatrixLink(raw)
		}
		if raw == "" {
			i++
			continue
		}
		pos := i
		i += len(raw)
		if !web && link.User == "" && link.Room == "" {
			continue
		}
		if pos > start {
			out = append(out, MessageSegment{Text: text[start:pos]})
		}
		out = append(out, MessageSegment{Text: raw, MatrixLink: link, Web: web})
		start = i
	}
	if start < len(text) || len(out) == 0 {
		out = append(out, MessageSegment{Text: text[start:]})
	}
	return out
}
