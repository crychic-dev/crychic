// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"fmt"

	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/event/extev"
	"maunium.net/go/mautrix/id"
)

// BotCommandErrorKind identifies why a slash command typed for a bot was not
// sent.
type BotCommandErrorKind uint8

const (
	// BotCmdErrArgs means the arguments do not fit the command description.
	BotCmdErrArgs BotCommandErrorKind = iota + 1
	// BotCmdErrAmbiguous means several bots describe the command, so it
	// must name one, as in /command@bot:example.org.
	BotCmdErrAmbiguous
	// BotCmdErrAmbiguousAliases means one bot advertises a shared alias.
	BotCmdErrAmbiguousAliases
)

// BotCommand describes a local command or a room bot command using MSC4391.
type BotCommand struct {
	Bot id.UserID
	// Builtin marks a command of the client itself, which no bot answers.
	Builtin bool
	*cmdschema.EventContent
}

// Description is the command's plain text description, or "" when it has
// none.
func (c BotCommand) Description() string {
	if c.EventContent == nil {
		return ""
	}
	return extensibleText(c.EventContent.Description)
}

func extensibleText(c *extev.TextContainer) string {
	if c == nil {
		return ""
	}
	for _, t := range c.Text {
		if t.MimeType == "" || t.MimeType == "text/plain" {
			return t.Body
		}
	}
	return ""
}

// BotCommandError reports a slash command that matched a bot command but
// could not be sent. Command is the matched command, or the first of the
// ambiguous ones.
type BotCommandError struct {
	Kind    BotCommandErrorKind
	Command BotCommand
	Bots    []id.UserID
	Err     error
}

func (e *BotCommandError) Error() string {
	switch e.Kind {
	case BotCmdErrAmbiguous:
		return fmt.Sprintf("several bots offer /%s: %v", e.Command.Command, e.Bots)
	case BotCmdErrAmbiguousAliases:
		return fmt.Sprintf("several commands of %s share an alias for /%s", e.Command.Bot, e.Command.Command)
	default:
		return fmt.Sprintf("invalid arguments for /%s: %v", e.Command.Command, e.Err)
	}
}

func (e *BotCommandError) Unwrap() error { return e.Err }
