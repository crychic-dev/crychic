// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"fmt"
	"html"
	"strings"

	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func formatRoomMentionLink(alias string) string {
	href := "https://matrix.to/#/" + alias
	return `<a href="` + html.EscapeString(href) + `">` + html.EscapeString(alias) + `</a>`
}

// protectRoomMentionsForMarkdown replaces bare #alias:server tokens outside
// Markdown backtick code spans with placeholders so underscores/punctuation
// inside room aliases are never mangled by Markdown, expanding them into
// matrix.to HTML links.
func protectRoomMentionsForMarkdown(text string) (string, []emotePlaceholder) {
	if !strings.Contains(text, "#") || !strings.Contains(text, ":") {
		return text, nil
	}
	var b strings.Builder
	b.Grow(len(text) + 32)
	var reps []emotePlaceholder
	n := len(text)
	inCodeTicks := 0

	for i := 0; i < n; {
		if text[i] == '`' {
			j := i
			for j < n && text[j] == '`' {
				j++
			}
			count := j - i
			b.WriteString(text[i:j])
			if inCodeTicks == 0 {
				inCodeTicks = count
			} else if count == inCodeTicks {
				inCodeTicks = 0
			}
			i = j
			continue
		}
		if inCodeTicks == 0 && text[i] == '#' {
			if raw := state.MentionAt(text, i); raw != "" {
				tok := fmt.Sprintf("PINGWINKROOM%dX", len(reps))
				for strings.Contains(text, tok) {
					tok += "Z"
				}
				reps = append(reps, emotePlaceholder{
					token:   tok,
					imgHTML: formatRoomMentionLink(raw),
				})
				b.WriteString(tok)
				i += len(raw)
				continue
			}
		}
		b.WriteByte(text[i])
		i++
	}
	if len(reps) == 0 {
		return text, nil
	}
	return b.String(), reps
}

func formatUserMentionLink(uid id.UserID, displayName string) string {
	label := strings.TrimSpace(displayName)
	if label == "" {
		label = string(uid)
	}
	href := "https://matrix.to/#/" + string(uid)
	return `<a href="` + html.EscapeString(href) + `">` + html.EscapeString(label) + `</a>`
}

// protectUserMentionsForMarkdown replaces @user:server tokens outside Markdown
// backtick code spans with alphanumeric placeholders so underscores/punctuation
// inside Matrix user IDs are never mangled by Markdown, and returns the unique
// list of mentioned user IDs along with HTML link replacements.
func protectUserMentionsForMarkdown(text string, members []state.Member) (string, []emotePlaceholder, []id.UserID) {
	if !strings.Contains(text, "@") {
		return text, nil, nil
	}
	memberNames := make(map[id.UserID]string, len(members))
	for _, m := range members {
		if m.UserID != "" {
			memberNames[m.UserID] = m.DisplayName
		}
	}

	var b strings.Builder
	b.Grow(len(text) + 32)
	var reps []emotePlaceholder
	var mentioned []id.UserID
	seen := make(map[id.UserID]struct{})
	n := len(text)
	inCodeTicks := 0

	for i := 0; i < n; {
		if text[i] == '`' {
			j := i
			for j < n && text[j] == '`' {
				j++
			}
			count := j - i
			b.WriteString(text[i:j])
			if inCodeTicks == 0 {
				inCodeTicks = count
			} else if count == inCodeTicks {
				inCodeTicks = 0
			}
			i = j
			continue
		}
		if inCodeTicks == 0 && text[i] == '@' {
			if rawID := state.MentionAt(text, i); rawID != "" {
				uid := id.UserID(rawID)
				if _, dup := seen[uid]; !dup {
					seen[uid] = struct{}{}
					mentioned = append(mentioned, uid)
				}
				tok := fmt.Sprintf("PINGWINKMENTION%dX", len(reps))
				for strings.Contains(text, tok) {
					tok += "Z"
				}
				reps = append(reps, emotePlaceholder{
					token:   tok,
					imgHTML: formatUserMentionLink(uid, memberNames[uid]),
				})
				b.WriteString(tok)
				i += len(rawID)
				continue
			}
		}
		b.WriteByte(text[i])
		i++
	}
	if len(reps) == 0 {
		return text, nil, nil
	}
	return b.String(), reps, mentioned
}
