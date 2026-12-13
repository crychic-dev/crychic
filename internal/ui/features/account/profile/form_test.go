// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package profile

import (
	"context"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"pingwink/internal/application/account"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/color"
)

func TestRestrictedFields(t *testing.T) {
	a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		off := func() bool { return false }
		gtk.NewDesign(cx, func() color.Pair { return color.System(color.SystemFacts{}) }, off, off).Attach(cx)
		save := func(context.Context, string) error { t.Error("not authorized"); return nil }
		p := account.NewProfile(t.Context(), account.ProfileValues{Name: "Alice"})
		return New(cx, p, Operations{Name: save, Zone: save, AllowName: off, AllowZone: off}, func() bool { return true }, off).Page(cx, "@me:test")
	}, nsgotest.Size(680, 700))
	if !a.Find("id:name-edit").Props.Disabled || !a.Find("id:profile-zone").Input.Disabled || !a.Find("id:profile-status").Input.Disabled {
		t.Fatal("restricted form enabled")
	}
}
