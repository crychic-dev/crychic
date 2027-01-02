// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestIsMobilePlatform(t *testing.T) {
	t.Parallel()
	if IsMobilePlatform(nil) {
		t.Error("no scope counts as mobile")
	}
	for os, want := range map[core.OS]bool{
		core.OSAndroid: true,
		core.OSIOS:     true,
		core.OSLinux:   false,
		core.OSMacOS:   false,
		core.OSWindows: false,
	} {
		var got bool
		nsgotest.Start(t, func(cx *core.Scope) core.Node {
			got = IsMobilePlatform(cx)
			return core.View{}
		}, nsgotest.Environment(core.Environment{OS: os}))
		if got != want {
			t.Errorf("isMobilePlatform on %s = %v, want %v", os, got, want)
		}
	}
}
