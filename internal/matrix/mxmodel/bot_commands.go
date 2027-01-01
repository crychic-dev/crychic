// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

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
