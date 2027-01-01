// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"
	"time"
)

func TestLoginTokenRemaining(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
	tok := LoginToken{Token: "tok", ExpiresAt: start.Add(time.Minute)}
	if got := tok.Remaining(start.Add(15 * time.Second)); got != 45*time.Second {
		t.Fatalf("Remaining = %v, want 45s", got)
	}
	if tok.Expired(start.Add(59 * time.Second)) {
		t.Fatal("token expired a second early")
	}
	if !tok.Expired(start.Add(time.Minute)) || tok.Remaining(start.Add(2*time.Minute)) != 0 {
		t.Fatal("token should be expired once ExpiresAt is reached")
	}
	if !(LoginToken{}).Expired(start) {
		t.Fatal("an empty token is never usable")
	}
}
