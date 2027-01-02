// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"strings"

	"maunium.net/go/mautrix/id"
)

// SlashCommand describes a supported composer slash command for autocomplete
// and execution. Usage and descriptions are localized in the UI layer by Name.
type SlashCommand struct {
	Name      string // without leading slash, e.g. "me"
	TakesArgs bool
}

// SlashCommands is the ordered catalog of supported slash commands.
var SlashCommands = []SlashCommand{
	{Name: "me", TakesArgs: true},
	{Name: "notice", TakesArgs: true},
	{Name: "plain", TakesArgs: true},
	{Name: "html", TakesArgs: true},
	{Name: "rawmsg", TakesArgs: true},
	{Name: "shrug", TakesArgs: true},
	{Name: "tableflip", TakesArgs: true},
	{Name: "unflip", TakesArgs: true},
	{Name: "fudu", TakesArgs: false},
	{Name: "join", TakesArgs: true},
	{Name: "leave", TakesArgs: false},
	{Name: "forget", TakesArgs: true},
	{Name: "invite", TakesArgs: true},
	{Name: "kick", TakesArgs: true},
	{Name: "ban", TakesArgs: true},
	{Name: "unban", TakesArgs: true},
	{Name: "mute", TakesArgs: true},
	{Name: "unmute", TakesArgs: true},
	{Name: "op", TakesArgs: true},
	{Name: "deop", TakesArgs: true},
	{Name: "topic", TakesArgs: true},
	{Name: "roomname", TakesArgs: true},
	{Name: "nick", TakesArgs: true},
	{Name: "myroomnick", TakesArgs: true},
	{Name: "myroomavatar", TakesArgs: true},
	{Name: "discardsession", TakesArgs: false},
	{Name: "upgraderoom", TakesArgs: false},
}

// ParseSlashCommand splits a leading-slash message into (name, args, isCommand).
// Messages starting with "//" are escaped literal text and return isCommand=false.
func ParseSlashCommand(text string) (name, args string, isCommand bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return "", "", false
	}
	rest := trimmed[1:]
	if rest == "" {
		return "", "", false
	}
	if idx := strings.IndexAny(rest, " \t\n"); idx >= 0 {
		return strings.ToLower(rest[:idx]), strings.TrimSpace(rest[idx+1:]), true
	}
	return strings.ToLower(rest), "", true
}

// CommandFeedbackKind identifies the localized toast shown after a slash command succeeds.
type CommandFeedbackKind uint8

const (
	CmdFeedbackNone CommandFeedbackKind = iota
	CmdFeedbackJoined
	CmdFeedbackLeft
	CmdFeedbackForgotten
	CmdFeedbackInvited
	CmdFeedbackKicked
	CmdFeedbackBanned
	CmdFeedbackUnbanned
	CmdFeedbackMuted
	CmdFeedbackUnmuted
	CmdFeedbackPowerLevelSet
	CmdFeedbackPowerLevelReset
	CmdFeedbackTopicUpdated
	CmdFeedbackRoomNameUpdated
	CmdFeedbackDisplayNameUpdated
	CmdFeedbackRoomDisplayNameUpdated
	CmdFeedbackRoomAvatarUpdated
	CmdFeedbackOutboundSessionReset
)

// CommandResult describes the outcome of executing a slash command.
type CommandResult struct {
	InviteHistory   InviteHistoryNotice
	Handled         bool
	FeedbackKind    CommandFeedbackKind
	FeedbackTarget  string
	FeedbackValue   string
	JoinedRoom      id.RoomID
	LeftRoom        bool
	OpenUpgradeRoom bool
	PickRoomAvatar  bool
	LocalNotice     string
}
