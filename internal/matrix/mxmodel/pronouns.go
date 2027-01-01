// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"crychic/internal/matrix/pronouns"
)

// CleanPronounsSummary makes raw safe to show: valid UTF-8, plain single-line
// text, trimmed and limited to MaxPronounsLength characters.
func CleanPronounsSummary(raw string) string {
	return pronouns.Clean(raw)
}

// ValidatePronouns checks the length limit. Control characters are cleaned
// when the summary is stored.
func ValidatePronouns(raw string) error {
	if err := pronouns.Validate(raw); err != nil {
		return ErrPronounsTooLong
	}
	return nil
}
