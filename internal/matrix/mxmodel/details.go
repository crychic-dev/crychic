// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
)

// RoomDetails holds rich Matrix room or space metadata sourced from hicli's
// local state database and in-memory store.
type RoomDetails struct {
	ID        id.RoomID
	IsSpace   bool
	Name      string
	Abbr      string
	Topic     string
	TopicHTML string
	AvatarMXC id.ContentURIString
	// BannerMXC is the MSC4221 banner of a joined room or space.
	BannerMXC  id.ContentURIString
	ColorIndex int

	CanonicalAlias id.RoomAlias
	AltAliases     []id.RoomAlias
	DMUserID       id.UserID

	JoinedMembers  int
	InvitedMembers int

	IsEncrypted   bool
	EncryptionAlg id.Algorithm

	JoinRule event.JoinRule
	// EditedJoinRule is the rule the settings start from: a change that was just
	// sent, or else the room's state.
	EditedJoinRule    event.JoinRule
	SettingsCaps      RoomSettingsCaps
	HistoryVisibility event.HistoryVisibility
	GuestAccess       event.GuestAccess
	RoomVersion       string
	Federated         bool
	HasFederateFlag   bool
	Creator           id.UserID
	CreatorName       string
	CreatorAvatarMXC  id.ContentURIString
	CreatedAt         time.Time
	YourPowerLevel    int
	HasYourRole       bool

	TombstoneBody        string
	TombstoneReplacement id.RoomID
	// TombstoneVia lists servers to join TombstoneReplacement through: the
	// server of the tombstone's sender, as the spec asks for room upgrades.
	TombstoneVia []string
	// Predecessor is the room this one was upgraded from, and
	// PredecessorVia the server of the create event's sender to join it
	// through.
	Predecessor    id.RoomID
	PredecessorVia []string

	// PolicyServer is the server name of the room's MSC4284 policy server,
	// empty when the room has none.
	PolicyServer string

	ChildRooms     int
	ChildSpaces    int
	ParentSpaces   []string
	ParentSpaceIDs []id.RoomID

	// Unjoined is true when previewing a room or space the user has not joined yet.
	Unjoined   bool
	JoinTarget string
	JoinVia    []string
	// Membership is the user's own membership in an unjoined room, such as
	// knock while a request to join waits for an answer.
	Membership event.Membership
	// WorldReadable reports that an unjoined room lets anyone read its
	// history; WorldReadableKnown is false until a summary said either way.
	WorldReadable      bool
	WorldReadableKnown bool
}

// maxRoomTagBytes is the Matrix limit on a tag name.
const maxRoomTagBytes = 255

// UserRoomTag returns the user-defined tag named name. ok is false when name
// is blank or the tag would exceed the Matrix length limit.
func UserRoomTag(name string) (tag event.RoomTag, ok bool) {
	name = strings.TrimSpace(name)
	tag = event.RoomTag("u." + name)
	return tag, name != "" && len(tag) <= maxRoomTagBytes
}

// UserDetails holds profile, presence, room role, and DM info for a Matrix user.
type UserDetails struct {
	UserID      id.UserID
	RoomID      id.RoomID
	DisplayName string
	Abbr        string
	AvatarMXC   id.ContentURIString
	ColorIndex  int
	Presence    state.PresenceState
	InRoom      bool
	IsBanned    bool
	HasRoomRole bool
	PowerLevel  int
	IsCreator   bool
	IsMuted     bool
	ExistingDM  id.RoomID
	IsSelf      bool
	TimeZone    string
}
