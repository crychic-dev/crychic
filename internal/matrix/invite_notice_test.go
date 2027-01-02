// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"testing"

	"crychic/internal/hicli/jsoncmd"
	"crychic/internal/matrix/mxmodel"
)

func TestInviteHistoryNoticesMatchHicli(t *testing.T) {
	t.Parallel()
	for ours, theirs := range map[mxmodel.InviteHistoryNotice]jsoncmd.InviteHistoryNotice{
		mxmodel.HistoryNoEligibleDevices: jsoncmd.HistoryNoEligibleDevices,
		mxmodel.HistoryShareFailed:       jsoncmd.HistoryShareFailed,
	} {
		if string(ours) != string(theirs) {
			t.Errorf("notice %q is %q in hicli", ours, theirs)
		}
	}
}
