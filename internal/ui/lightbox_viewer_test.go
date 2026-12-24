// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestLightboxSwipeOffsetResistsAtEdges(t *testing.T) {
	const width core.Points = 100
	if got := lightboxSwipeOffset(-50, width, true, true); got != -50 {
		t.Fatalf("inside offset = %v, want -50", got)
	}
	past := lightboxSwipeOffset(-160, width, true, true)
	if past >= -100 || past <= -160 {
		t.Fatalf("past end offset = %v, want resisted between -160 and -100", past)
	}
	resisted := lightboxSwipeOffset(60, width, false, true)
	if resisted <= 0 || resisted >= 60 {
		t.Fatalf("missing prev offset = %v, want resisted between 0 and 60", resisted)
	}
	resisted = lightboxSwipeOffset(-60, width, true, false)
	if resisted >= 0 || resisted <= -60 {
		t.Fatalf("missing next offset = %v, want resisted between 0 and -60", resisted)
	}
	if got := lightboxSwipeOffset(-50, 0, true, true); got != 0 {
		t.Fatalf("zero width offset = %v, want 0", got)
	}
}

func TestLightboxSwipeCommit(t *testing.T) {
	const width core.Points = 400
	cases := []struct {
		name    string
		dx      core.Points
		vx      core.Points
		canPrev bool
		canNext bool
		want    lightboxPageStep
	}{
		{"short slow drag", -40, 0, true, true, lightboxStepNone},
		{"past distance next", -120, 0, true, true, lightboxStepNext},
		{"past distance prev", 120, 0, true, true, lightboxStepPrev},
		{"fast flick next", -30, -900, true, true, lightboxStepNext},
		{"fast flick prev", 30, 900, true, true, lightboxStepPrev},
		{"flick below minimum", -12, -2000, true, true, lightboxStepNone},
		{"no next neighbor", -200, 0, true, false, lightboxStepNone},
		{"no prev neighbor", 200, 0, false, true, lightboxStepNone},
		{"drag away from available next", 200, 0, false, true, lightboxStepNone},
		{"drag away from available prev", -200, 0, true, false, lightboxStepNone},
	}
	for _, tc := range cases {
		if got := lightboxSwipeCommit(tc.dx, tc.vx, width, tc.canPrev, tc.canNext); got != tc.want {
			t.Errorf("%s: commit(%v, %v) = %v, want %v", tc.name, tc.dx, tc.vx, got, tc.want)
		}
	}
}
