// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/mxrich"
	"crychic/internal/state"
)

func matrixEncodeOptions(formatted bool, packs []state.CustomEmojiPack, members []state.Member) mxrich.EncodeOptions {
	if !formatted {
		return mxrich.EncodeOptions{PlainOnly: true}
	}
	emotes := NewEmoteIndex(packs)
	var memberNames map[id.UserID]string
	if len(members) > 0 {
		memberNames = make(map[id.UserID]string, len(members))
		for _, m := range members {
			if m.UserID != "" {
				// Other clients label the pill themselves, so it carries the
				// name without the user ID that disambiguation adds.
				memberNames[m.UserID] = state.NameBesideUserID(m.DisplayName, m.UserID)
			}
		}
	}
	return mxrich.EncodeOptions{
		ResolveUserDisplayName: func(uid id.UserID) string {
			return memberNames[uid]
		},
		ResolveEmote: func(sc string) (mxrich.EmoteInfo, bool) {
			em, ok := emotes.Resolve(sc)
			if !ok {
				return mxrich.EmoteInfo{}, false
			}
			short := typeableShortcode(em.Shortcode)
			if short == "" {
				short = sc
			}
			alt := strings.TrimSpace(em.Body)
			if alt == "" {
				alt = short
			}
			return mxrich.EmoteInfo{
				Src:       em.URL,
				Shortcode: short,
				Alt:       alt,
			}, true
		},
		ClaimedEmote: emotes.Claims,
		ExpandUnicodeEmoji: func(sc string) (string, bool) {
			if em, ok := base.EmojiByShortcode(sc); ok {
				return em.Emoji, true
			}
			return "", false
		},
	}
}

// BuildDraftContent encodes draft (either a live Rich Text AST or raw Markdown
// source text) into a Matrix m.text message payload, expanding MSC2545
// :shortcode: custom emojis, standard Unicode emoji shortcodes, and
// @user:server / #room:server mentions unless formatted is false.
func BuildDraftContent(draft mxrich.Draft, formatted bool, packs []state.CustomEmojiPack, members []state.Member) *event.MessageEventContent {
	return draft.EncodeMatrix(matrixEncodeOptions(formatted, packs, members))
}

func ValidPackMXC(uri id.ContentURIString) bool {
	parsed, err := uri.Parse()
	return err == nil && id.ValidateServerName(parsed.Homeserver) && id.IsValidMediaID(parsed.FileID)
}

// ImageSourcePackRef is an MSC4459 image pack reference linking an mxc:// URI
// back to its source room state pack.
type ImageSourcePackRef struct {
	RoomID    id.RoomID `json:"room_id"`
	Via       []string  `json:"via,omitempty"`
	StateKey  string    `json:"state_key"`
	Shortcode string    `json:"shortcode,omitempty"`
}

// SanitizeEmojiShortcode normalizes a user-provided custom emoji shortcode.
func SanitizeEmojiShortcode(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, ":")
	s = strings.ReplaceAll(s, " ", "_")
	return s
}

func sanitizePackShortcodePrefix(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	prevUnderscore := true
	for _, r := range strings.TrimSpace(raw) {
		switch r {
		case ' ', '\t', '\r', '\n', ':', '`', '<', '>', '_':
			if !prevUnderscore {
				b.WriteByte('_')
				prevUnderscore = true
			}
		default:
			b.WriteRune(r)
			prevUnderscore = false
		}
	}
	return strings.Trim(b.String(), "_")
}
