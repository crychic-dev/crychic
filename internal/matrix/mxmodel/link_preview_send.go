// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"net/url"

	"maunium.net/go/mautrix/event"

	"crychic/internal/matrix/mxlink"
	"crychic/internal/mxrich"
)

// LinkPreviewCandidate returns the link in a draft that a sent message would
// carry a preview for.
func LinkPreviewCandidate(draft mxrich.Draft) string {
	for span := range draft.ProseSpans() {
		if span.InSpoiler {
			continue
		}
		if span.LinkHref != "" {
			if u, err := url.Parse(span.LinkHref); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && !mxlink.IsPermalinkURL(u) {
				return span.LinkHref
			}
			continue
		}
		if u := PreviewCandidateURL(string(event.MsgText), span.Text); u != "" {
			return u
		}
	}
	return ""
}
