// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"slices"
	"testing"

	"crychic/internal/matrix/mxmodel"
)

func TestMergeDirectoryRooms(t *testing.T) {
	t.Parallel()
	bridged := []mxmodel.DirectoryRoom{{RoomID: "!m", Alias: "#irc_#m"}}
	listed := []mxmodel.DirectoryRoom{{RoomID: "!a", Name: "Alpha"}, {RoomID: "!m", Name: "Matrix"}}
	got := mergeDirectoryRooms(bridged, listed)
	want := []mxmodel.DirectoryRoom{{RoomID: "!m", Alias: "#irc_#m"}, {RoomID: "!a", Name: "Alpha"}}
	if !slices.Equal(got, want) {
		t.Fatalf("rooms = %+v", got)
	}
	if got := mergeDirectoryRooms(nil, listed); !slices.Equal(got, listed) {
		t.Fatalf("without bridged rooms the list stays: %+v", got)
	}
	// Duplicates from later pages keep Joined and fill an empty Via.
	first := []mxmodel.DirectoryRoom{{RoomID: "!m", Via: "own.example"}}
	second := []mxmodel.DirectoryRoom{{RoomID: "!m", Joined: true, Via: "remote.example"}}
	got = mergeDirectoryRooms(first, second)
	if len(got) != 1 || !got[0].Joined || got[0].Via != "own.example" {
		t.Fatalf("merged duplicate = %+v, want Joined with original Via", got)
	}
}

func TestMergeDirectoryUsers(t *testing.T) {
	t.Parallel()
	listed := []mxmodel.DirectoryUser{{UserID: "@alice:x", DisplayName: "Alice"}}
	bridged := []mxmodel.DirectoryUser{{UserID: "@alice:x", DisplayName: "alice"}, {UserID: "@irc_bob:x", DisplayName: "bob"}}
	got := mergeDirectoryUsers(listed, bridged)
	want := []mxmodel.DirectoryUser{{UserID: "@alice:x", DisplayName: "Alice"}, {UserID: "@irc_bob:x", DisplayName: "bob"}}
	if !slices.Equal(got, want) {
		t.Fatalf("users = %+v", got)
	}
}
