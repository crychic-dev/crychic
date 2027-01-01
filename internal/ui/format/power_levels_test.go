// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"math"
	"testing"

	"crychic/internal/locales"
)

func TestFormatUserRoomRole(t *testing.T) {
	msgs := locales.In("en")
	if got := UserRoomRole(msgs, math.MaxInt, true, false); got != "Creator" {
		t.Fatalf("creator role = %q, want Creator", got)
	}
	if got := UserRoomRole(msgs, -1, false, true); got != "Muted (-1)" {
		t.Fatalf("muted role = %q, want Muted (-1)", got)
	}
	if got := UserRoomRole(msgs, 50, false, false); got != "Moderator (50)" {
		t.Fatalf("mod role = %q, want Moderator (50)", got)
	}
	if got := UserRoomRole(msgs, 100, false, false); got != "Admin (100)" {
		t.Fatalf("admin role = %q, want Admin (100)", got)
	}
}
