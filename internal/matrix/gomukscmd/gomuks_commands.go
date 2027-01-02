// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gomukscmd

import (
	"cmp"
	"slices"

	"crychic/internal/hicli/cmdspec"
	"crychic/internal/matrix/mxmodel"
)

var gomuksCommands = func() []mxmodel.BotCommand {
	var commands []mxmodel.BotCommand
	for _, def := range cmdspec.CommandDefinitions {
		switch def.Command {
		case cmdspec.Redact, cmdspec.Raw, cmdspec.UnencryptedRaw, cmdspec.RawState,
			cmdspec.AddAlias, cmdspec.DelAlias, cmdspec.ConvertToDM, cmdspec.ConvertToRoom,
			cmdspec.PowerLevel, cmdspec.Poll:
			commands = append(commands, mxmodel.BotCommand{Bot: cmdspec.FakeGomuksSender, Builtin: true, EventContent: def})
		}
	}
	slices.SortFunc(commands, func(a, b mxmodel.BotCommand) int { return cmp.Compare(a.Command, b.Command) })
	return commands
}()

// GomuksCommands lists the additional local commands. The schemas are shared
// and read-only; insert their names without a bot suffix.
func GomuksCommands() []mxmodel.BotCommand { return slices.Clone(gomuksCommands) }
