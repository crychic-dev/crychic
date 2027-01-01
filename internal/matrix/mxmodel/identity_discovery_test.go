// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"
)

func TestParseThreePIDQuery(t *testing.T) {
	cases := []struct {
		in   string
		want ThreePID
		ok   bool
	}{
		{" Alice@Example.ORG ", ThreePID{Medium: ThreePIDEmail, Address: "Alice@example.org"}, true},
		{"+81 90-1234-5678", ThreePID{Medium: ThreePIDPhone, Address: "819012345678"}, true},
		{"+1 (415) 555.0100", ThreePID{Medium: ThreePIDPhone, Address: "14155550100"}, true},
		{"+44", ThreePID{}, false},
		{"+0 123 456 789", ThreePID{}, false},
		{"+1234567890123456", ThreePID{}, false},
		{"+1 415 abc", ThreePID{}, false},
		{"09012345678", ThreePID{}, false},
		{"@alice:example.org", ThreePID{}, false},
		{"alice", ThreePID{}, false},
		{"", ThreePID{}, false},
	}
	for _, c := range cases {
		got, ok := ParseThreePIDQuery(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseThreePIDQuery(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
