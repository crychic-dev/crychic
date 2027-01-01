// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"
)

// AccountNotifySettings are the account's notification settings that every
// device shares, read from and written to the standard push rules the way
// Element's notification settings do, so both clients show the same values.
// compat(element)
type AccountNotifySettings struct {
	Muted         bool
	GroupsAll     bool
	DMsAll        bool
	UserMentions  bool
	RoomMentions  bool
	Invites       bool
	SoundDMs      bool
	SoundMentions bool
	KeywordsOn    bool
	Keywords      []string
}

const (
	keywordRuleIDForbidden = "/\\"
)

// ValidNotifyKeyword reports whether keyword can name a keyword rule: rule
// IDs are path segments, so slashes are refused.
func ValidNotifyKeyword(keyword string) bool {
	return keyword != "" && !strings.ContainsAny(keyword, keywordRuleIDForbidden)
}
