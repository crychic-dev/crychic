// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package roomstate

import (
	"cmp"
	"crychic/internal/hicli/database"
	"crychic/internal/matrix/mxmodel"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"

	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/id"
)

// parseBotCommandDescription validates the schema and binds the command to its sender.
func parseBotCommandDescription(sender id.UserID, stateKey string, content jsontext.Value) (*cmdschema.EventContent, bool) {
	if sender == "" || len(content) == 0 {
		return nil, false
	}
	var ec cmdschema.EventContent
	if err := json.Unmarshal(content, &ec); err != nil || !ec.IsValid() {
		return nil, false
	}
	if ec.StateKey(sender) != stateKey {
		return nil, false
	}
	return &ec, true
}

// botCommandCache holds the valid command descriptions of each loaded room,
// keyed by state key.
type botCommandCache map[id.RoomID]map[string]cachedBotCommand

// cachedBotCommand keeps the event a command came from, whose redaction
// removes it.
type cachedBotCommand struct {
	mxmodel.BotCommand
	eventID id.EventID
}

// apply records the current command description event under stateKey,
// dropping the previous one when the new one is invalid or redacted.
func (c botCommandCache) apply(roomID id.RoomID, ev *database.Event) {
	stateKey := *ev.StateKey
	ec, ok := parseBotCommandDescription(ev.Sender, stateKey, ev.Content)
	ok = ok && ev.RedactedBy == ""
	if !ok {
		if room := c[roomID]; room != nil {
			delete(room, stateKey)
			if len(room) == 0 {
				delete(c, roomID)
			}
		}
		return
	}
	if c[roomID] == nil {
		c[roomID] = make(map[string]cachedBotCommand)
	}
	c[roomID][stateKey] = cachedBotCommand{mxmodel.BotCommand{Bot: ev.Sender, EventContent: ec}, ev.ID}
}

func (c botCommandCache) redact(roomID id.RoomID, eventID id.EventID) {
	for key, cmd := range c[roomID] {
		if cmd.eventID == eventID {
			delete(c[roomID], key)
		}
	}
}

// forRoom lists the room's commands whose bot is joined, sorted by
// command then bot. Commands of a bot that left are hidden.
func (c botCommandCache) forRoom(roomID id.RoomID, joined func(id.UserID) bool) []mxmodel.BotCommand {
	room := c[roomID]
	if len(room) == 0 {
		return nil
	}
	out := make([]mxmodel.BotCommand, 0, len(room))
	for _, cmd := range room {
		if joined(cmd.Bot) {
			out = append(out, cmd.BotCommand)
		}
	}
	slices.SortFunc(out, func(a, b mxmodel.BotCommand) int {
		return cmp.Or(cmp.Compare(a.Command, b.Command), cmp.Compare(a.Bot, b.Bot))
	})
	return out
}
