// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/locales"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/features/account/signin"
	"pingwink/internal/ui/foundation/typography"
	"pingwink/internal/ui/runtime"
)

// Pages mounts the same content for a live window and a confined scene.
// Current returns a stable pointer for one authenticated generation. It
// changes only on sign-in or sign-out, not on ordinary store revisions.
// The host supplies the graph clock and confines platform operations before
// entering this constructor; no desktop source or service is opened here.
type Pages struct {
	Design     gtk.Design
	Current    func() *runtime.Account
	Discover   func(context.Context, string) (signin.Methods, error)
	Navigation runtime.Navigation
}

func (p Pages) Mount(cx *core.Scope) core.Node {
	if p.Current == nil || p.Navigation.Preferences == nil || !p.Design.Attach(cx) {
		return gtk.Center(core.Text{TestID: "account-unavailable", Content: locales.ErrClientUnavailable(cx)})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if a := p.Current(); a == nil {
			if p.Discover != nil {
				return signin.Login(cx, p.Discover)
			}
		} else if a.Ready() {
			return runtime.Workspace(cx, *a, p.Navigation)
		}
		unavailable := gtk.Line(cx, func() string { return locales.ErrClientUnavailable(cx) }, typography.Heading)
		unavailable.TestID = "account-unavailable"
		return gtk.Center(unavailable)
	})
}
