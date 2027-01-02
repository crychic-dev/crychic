// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package gomukscmd

import (
	"testing"

	"crychic/internal/hicli/cmdspec"
)

func TestGomuksCommandCatalog(t *testing.T) {
	t.Parallel()
	if len(GomuksCommands()) == 0 {
		t.Fatal("no local commands")
	}
	for _, cmd := range GomuksCommands() {
		if !cmd.Builtin || cmd.Bot != cmdspec.FakeGomuksSender {
			t.Fatalf("%s not marked local", cmd.Command)
		}
	}
}
