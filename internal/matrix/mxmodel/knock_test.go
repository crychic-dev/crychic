// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"

	"maunium.net/go/mautrix/event"
)

func TestJoinRuleAllowsKnock(t *testing.T) {
	t.Parallel()
	for rule, want := range map[event.JoinRule]bool{
		event.JoinRuleKnock:           true,
		event.JoinRuleKnockRestricted: true,
		event.JoinRulePublic:          false,
		event.JoinRuleInvite:          false,
		event.JoinRuleRestricted:      false,
		"":                            false,
	} {
		if got := JoinRuleAllowsKnock(rule); got != want {
			t.Errorf("%q: got %v", rule, got)
		}
	}
}
