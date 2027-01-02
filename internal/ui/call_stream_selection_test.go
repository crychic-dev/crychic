// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"crychic/internal/state"
)

func TestCallStreamPriority(t *testing.T) {
	t.Parallel()
	alice := state.CallStream{ID: "cam-a", MemberID: "alice"}
	bob := state.CallStream{ID: "cam-b", MemberID: "bob"}
	aShare := state.CallStream{ID: "share-a", MemberID: "alice", Kind: state.CallStreamScreen}
	bShare := state.CallStream{ID: "share-b", MemberID: "bob", Kind: state.CallStreamScreen}
	self := state.CallStream{ID: "0", MemberID: "local"}
	selfShare := state.CallStream{ID: "1", MemberID: "local", Kind: state.CallStreamScreen}
	st := state.ActiveCall{InstanceID: 1, Phase: state.CallConnected, LocalMemberID: "local", Speaking: map[string]bool{"bob": true}}
	var sel callStreamSelection
	check := func(want, pin, speaker string, streams ...state.CallStream) {
		t.Helper()
		st.Streams = append(streams, self, selfShare)
		if got := sel.primary(st, pin, speaker); got.ID != want {
			t.Fatalf("pin %q, speaker %q, streams %+v: got %q, want %q", pin, speaker, streams, got.ID, want)
		}
	}
	check("", "", "")
	check("", "stream:1", "")
	check("cam-a", "member:local", "", bob, alice)
	check("cam-b", "", "cam-b", alice, bob)
	check("cam-b", "", "", bob, alice)
	check("share-b", "", "cam-b", bShare, alice, bob)
	check("share-b", "", "cam-b", aShare, alice, bob, bShare)
	check("cam-a", "member:alice", "cam-b", aShare, bShare, alice, bob)
	check("share-b", "missing", "cam-b", aShare, bShare, alice, bob)
	check("share-a", "stream:share-a", "cam-b", bShare, aShare, bob)
	aShare.Muted = true
	check("share-b", "stream:share-a", "cam-b", aShare, bShare, alice, bob)
	check("cam-b", "", "cam-b", alice, bob)
	st.InstanceID++
	check("cam-a", "", "", bob, alice)
	check("share-a", "", "", bShare, state.CallStream{ID: "share-a", MemberID: "alice", Kind: state.CallStreamScreen})
	bob.Muted = true
	check("cam-a", "member:bob", "cam-b", bob, alice)
	check("", "", "", bob, aShare)
}

func TestCallStreamSpeakerHold(t *testing.T) {
	a, app := newCallTestApp(t, nil)
	st := state.ActiveCall{
		RoomID: "!other:example.org", Phase: state.CallConnected, LocalMemberID: "local",
		Streams: []state.CallStream{{ID: "a", MemberID: "alice"}, {ID: "b", MemberID: "bob"}},
	}
	setSpeaker := func(member string) {
		app.Post(func() {
			st.Speaking = map[string]bool{member: true}
			a.activeCall.Set(st)
		})
		app.Settle()
	}
	want := func(id string) {
		t.Helper()
		app.Find("id:call-dock-preview >> id:call-stream-surface-" + id)
	}
	setSpeaker("bob")
	app.Advance(time.Second)
	want("a")
	setSpeaker("alice")
	app.Advance(time.Second)
	want("a")
	setSpeaker("bob")
	app.Advance(time.Second)
	st.Quality = state.CallQualityFair
	setSpeaker("bob")
	app.Advance(499 * time.Millisecond)
	want("a")
	app.Advance(time.Millisecond)
	want("b")
	setSpeaker("local")
	app.Advance(2 * time.Second)
	want("b")
}
