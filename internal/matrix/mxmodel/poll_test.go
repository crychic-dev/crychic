// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"fmt"
	"slices"
	"testing"
)

func TestPollDraftClean(t *testing.T) {
	t.Parallel()
	d, ok := PollDraft{Question: " Lunch? ", Answers: []string{" Sushi ", "", "  ", "Pizza"}, MaxSelections: 5}.Clean()
	if !ok || d.Question != "Lunch?" || !slices.Equal(d.Answers, []string{"Sushi", "Pizza"}) || d.MaxSelections != 2 {
		t.Fatalf("Clean() = %+v, %v", d, ok)
	}
	if d, _ := (PollDraft{Question: "Q", Answers: []string{"a", "b"}}).Clean(); d.MaxSelections != 1 {
		t.Fatalf("MaxSelections = %d, want 1", d.MaxSelections)
	}
	for _, bad := range []PollDraft{
		{Question: " ", Answers: []string{"a", "b"}},
		{Question: "Q", Answers: []string{"a", " "}},
		{Question: "Q", Answers: make([]string, 21)},
	} {
		if bad.Question == "Q" && len(bad.Answers) == 21 {
			for i := range bad.Answers {
				bad.Answers[i] = fmt.Sprint(i)
			}
		}
		if _, ok := bad.Clean(); ok {
			t.Fatalf("Clean(%+v) ok, want refused", bad)
		}
	}
}
