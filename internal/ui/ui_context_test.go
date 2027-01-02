// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

func TestProfileBannerUsesMountScope(t *testing.T) {
	t.Parallel()
	a := newUnmountedTestApp()
	banner := a.profileBannerImage(nil, nil, "alice", false)
	var used bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		kit.ProvideEnv(cx, kit.Env{Roles: func() theme.Roles {
			used = true
			return a.roles()
		}})
		return banner
	}, nsgotest.Size(300, 100))
	app.Settle()
	if !used {
		t.Error("logo wall did not read the mounted scope's roles")
	}
}
