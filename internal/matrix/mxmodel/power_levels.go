// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"slices"

	"maunium.net/go/mautrix/id"
)

var (
	ErrCannotModifyCreator = errors.New("cannot modify room creator power level")
	ErrInvalidUserID       = errors.New("invalid Matrix user ID")
)

// RoomPowerLevelsSnapshot is a read-only view of a room's effective power levels.
type RoomPowerLevelsSnapshot struct {
	UsersDefault     int
	EventsDefault    int
	StateDefault     int
	Invite           int
	Kick             int
	Ban              int
	Redact           int
	NotifyRoom       int
	Events           map[string]int
	Users            map[id.UserID]int
	Creators         []id.UserID
	IsEncrypted      bool
	SendThreshold    int
	OwnUserID        id.UserID
	OwnPowerLevel    int
	OwnIsCreator     bool
	CanEdit          bool
	PowerLevelsLevel int
}

// IsCreator reports whether userID is a room v12+ privileged creator.
func (s RoomPowerLevelsSnapshot) IsCreator(userID id.UserID) bool {
	return slices.Contains(s.Creators, userID)
}

// EffectiveUserLevel returns userID's effective power level under this snapshot.
func (s RoomPowerLevelsSnapshot) EffectiveUserLevel(userID id.UserID) int {
	if level, ok := s.Users[userID]; ok {
		return level
	}
	return s.UsersDefault
}

// IsMuted reports whether userID is currently below the room's message send threshold.
func (s RoomPowerLevelsSnapshot) IsMuted(userID id.UserID) bool {
	if s.IsCreator(userID) {
		return false
	}
	return s.EffectiveUserLevel(userID) < s.SendThreshold
}

// RoomPowerLevelsPatch describes desired room power level values to commit.
type RoomPowerLevelsPatch struct {
	UsersDefault  int
	EventsDefault int
	StateDefault  int
	Invite        int
	Kick          int
	Ban           int
	Redact        int
	NotifyRoom    int
	Events        map[string]int
	Users         map[id.UserID]int
}
