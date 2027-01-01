// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"encoding/json/jsontext"
	"time"

	"maunium.net/go/mautrix/id"
)

// StickyEvent is an MSC4354 sticky event that is still sticky: the
// homeserver keeps delivering it to the room's joined members, whatever the
// timeline limit or history visibility, until ExpiresAt.
type StickyEvent struct {
	RoomID  id.RoomID
	EventID id.EventID
	Sender  id.UserID
	// Type is the decrypted type once an encrypted event is decrypted.
	Type      string
	Encrypted bool
	// StickyKey is content.sticky_key, which places the event in an
	// ephemeral map (see Current). It is empty for events
	// outside one and for encrypted events not yet decrypted.
	StickyKey string
	// Content is the decrypted content, or the plain content when unencrypted.
	Content jsontext.Value
	// MegolmSessionID is the session that encrypted the event.
	MegolmSessionID id.SessionID
	// Timestamp is the event's origin_server_ts.
	Timestamp time.Time
	// Duration is the sticky duration the sender asked for, capped at
	// event.MaxStickyDuration.
	Duration  time.Duration
	ExpiresAt time.Time
}

// StickyMapKey is a key of the per-room ephemeral map that MSC4354 builds
// from sticky events, such as a MatrixRTC member's device.
type StickyMapKey struct {
	Sender    id.UserID
	Type      string
	StickyKey string
}

// CurrentStickyEvents returns, for each ephemeral map key among evts, the
// event that holds its current value. Following MSC4354, that is the one
// its homeserver meant to expire last, origin_server_ts plus sticky
// duration, then the highest event ID; arrival order plays no part, so
// every client settles on the same event. Events without a sticky key are
// not in a map and are left out. The duration is the one capped at an hour,
// as the local database keeps no other.
func CurrentStickyEvents(evts []StickyEvent) map[StickyMapKey]StickyEvent {
	current := make(map[StickyMapKey]StickyEvent)
	for _, e := range evts {
		if e.StickyKey == "" {
			continue
		}
		key := StickyMapKey{Sender: e.Sender, Type: e.Type, StickyKey: e.StickyKey}
		if prev, ok := current[key]; !ok || valueNewer(e, prev) {
			current[key] = e
		}
	}
	return current
}

func valueNewer(a, b StickyEvent) bool {
	if c := a.Timestamp.Add(a.Duration).Compare(b.Timestamp.Add(b.Duration)); c != 0 {
		return c > 0
	}
	return a.EventID > b.EventID
}
