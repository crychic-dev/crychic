// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"testing"

	"crychic/internal/state"
)

func TestBuildMessagePreviewLocation(t *testing.T) {
	t.Parallel()
	msg := &state.Message{MsgType: "m.location", Body: "geo:1,2", Location: &state.Location{Description: "Office"}}
	p := BuildMessagePreview(msg, "", true)
	if p.Kind != state.PreviewLocation || p.Text != "Office" {
		t.Fatalf("preview = %+v, want location Office", p)
	}
}
