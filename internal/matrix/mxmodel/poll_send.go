// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"
)

// PollDraft is a poll the user is about to send.
type PollDraft struct {
	Question string
	Answers  []string
	// MaxSelections is how many answers one voter may pick, at least 1.
	MaxSelections int
	// Disclosed shows the results while the poll is open.
	Disclosed bool
}

// MinPollAnswers is the fewest answers a poll can be sent with.
const MinPollAnswers = 2

// Clean trims the draft and drops empty answers, then reports whether it can
// be sent: it needs a question and 2 to 20 answers.
func (d PollDraft) Clean() (PollDraft, bool) {
	out := PollDraft{Question: strings.TrimSpace(d.Question), MaxSelections: d.MaxSelections, Disclosed: d.Disclosed}
	for _, answer := range d.Answers {
		if answer = strings.TrimSpace(answer); answer != "" {
			out.Answers = append(out.Answers, answer)
		}
	}
	out.MaxSelections = max(1, min(out.MaxSelections, len(out.Answers)))
	ok := out.Question != "" && len(out.Answers) >= MinPollAnswers && len(out.Answers) <= MaxPollAnswers
	return out, ok
}
