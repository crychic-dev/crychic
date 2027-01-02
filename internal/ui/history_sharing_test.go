// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"slices"
	"testing"

	"maunium.net/go/mautrix/id"

	"crychic/internal/matrix/mxmodel"
)

func TestInviteDialogHistorySharingHint(t *testing.T) {
	t.Parallel()
	a, app := newMutualRoomsUITestApp(t, "en-US")
	rooms := map[id.RoomID]mxmodel.HistorySharing{
		"!r1:example.org": {Shared: true, EventID: "$v1"},
	}
	serviceFor(a).RoomHistorySharingFn = func(roomID id.RoomID) mxmodel.HistorySharing { return rooms[roomID] }
	const hint = "They may be able to read earlier messages in this room"

	a.openInviteDialog("!r1:example.org")
	app.Settle()
	requireTexts(t, app, "Invite to Room", hint)

	a.dismissModal("invite-user")
	app.Settle()
	a.openInviteDialog("!r2:example.org")
	app.Settle()
	requireTexts(t, app, "Invite to Room")
	if slices.Contains(app.Texts(), hint) {
		t.Fatal("invite hint shown for a room that does not share history")
	}
}

func TestKnockRequestsHistorySharingHint(t *testing.T) {
	t.Parallel()
	const hint = "People you approve may be able to read earlier messages in this room"
	shared := func(id.RoomID) mxmodel.HistorySharing { return mxmodel.HistorySharing{Shared: true} }

	a, app, _ := newKnockModeratorTestApp(t, mxmodel.RoomModerationCaps{OwnPowerLevel: 100, CanInvite: true, CanKick: true})
	serviceFor(a).RoomHistorySharingFn = shared
	a.openKnockRequestsDialog("!r1:example.org")
	app.Advance(0)
	requireTexts(t, app, "Requests to Join", hint)

	// Someone who can only deny invites nobody.
	a, app, _ = newKnockModeratorTestApp(t, mxmodel.RoomModerationCaps{OwnPowerLevel: 100, CanKick: true})
	serviceFor(a).RoomHistorySharingFn = shared
	a.openKnockRequestsDialog("!r1:example.org")
	app.Advance(0)
	requireTexts(t, app, "Requests to Join")
	if slices.Contains(app.Texts(), hint) {
		t.Fatal("hint shown to someone who cannot approve")
	}
}
