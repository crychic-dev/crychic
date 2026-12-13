// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/internal/application/composer"
	"pingwink/internal/application/timeline"
	"pingwink/internal/locales"
	"pingwink/internal/matrix"
	"pingwink/internal/state"
	"pingwink/internal/ui/features/account/profile"
	"pingwink/internal/ui/features/account/signin"
	"pingwink/internal/ui/runtime"
)

func (c *Connection) pages(cx *core.Scope, revision func() int) Pages {
	if c == nil || c.Store == nil || c.Service == nil {
		return Pages{}
	}
	generation := core.NewMemo(cx, func() *matrix.SignIn { revision(); return c.Service.CurrentSignIn() })
	binding := core.NewMemo(cx, func() *runtime.Account {
		a := generation.Get()
		if a == nil {
			return nil
		}
		return &runtime.Account{
			Lifetime: a.Context(), User: a.UserID(), Store: c.Store, Revision: revision,
			Available: func() bool { return c.available(a) },
			Profile: profile.Operations{
				Name: a.SaveDisplayName, Status: a.SavePresenceMessage, Zone: a.SaveTimeZone,
				AllowName: func() bool { revision(); return a.Current() && c.Service.ServerCapabilities().CanSetDisplayName },
				AllowZone: func() bool { revision(); return a.Current() && c.Service.ServerCapabilities().CanSetTimeZone },
				ValidZone: func(s string) bool { _, ok := matrix.ParseTimeZone(s); return ok },
			},
			Pictures: portraits{a}, InvitePictures: func() bool { return a.Current() && c.Service.ShouldShowInviteAvatars() },
			Verify: func(ctx context.Context, key string) error {
				if !a.Current() {
					return context.Canceled
				}
				return c.Service.Verify(ctx, key)
			},
			Prepare: func(page *timeline.Page) (func() bool, func(context.Context), error) {
				batch, err := a.PrepareHistoryPage(page.Context(), page.View(), page.Stream(), page.Direction() == timeline.Newer)
				if err != nil {
					return nil, nil, err
				}
				return batch.Install, batch.Publish, nil
			},
			Save: a.RecordReading,
			Deliver: func(view *state.TimelineView, d composer.Draft, formatted bool) composer.Delivery {
				return a.TextDelivery(view, d.Text, formatted, d.Reply, d.Edit)
			},
		}
	})
	return Pages{Current: binding.Get, Discover: c.discover}
}

func (c *Connection) available(a *matrix.SignIn) bool {
	var ok bool
	c.Store.WithRLock(func(st *state.Store) {
		ok = st.Account.Verified && st.Account.UserID == a.UserID() && a.Current()
	})
	return ok
}

func (c *Connection) discover(ctx context.Context, address string) (signin.Methods, error) {
	info, err := c.Service.DiscoverAndGetFlows(ctx, address)
	if err != nil {
		return signin.Methods{}, err
	}
	methods := signin.Methods{Server: info.HomeserverURL, User: info.PrefillUser}
	if info.SupportsPassword && strings.HasPrefix(info.HomeserverURL, "https://") {
		methods.Password = func(ctx context.Context, user, pass string) error {
			return c.Service.Login(ctx, info.HomeserverURL, user, pass)
		}
	}
	if info.SupportsBrowser() {
		methods.Browser = func(ctx context.Context, open func(string)) error {
			return c.Service.LoginBrowser(ctx, info, callbackCopy, open)
		}
	}
	return methods, nil
}

func callbackCopy(lang string) matrix.AuthCallbackCopy {
	tag := locales.Catalog.Match(strings.TrimSpace(strings.Split(strings.Split(lang, ",")[0], ";")[0]))
	m := locales.In(tag)
	return matrix.AuthCallbackCopy{Lang: tag, SignedInTitle: m.AuthCallbackSignedInTitle(), FailedTitle: m.AuthCallbackFailedTitle(), Success: m.AuthCallbackSuccess(), Cancelled: m.AuthCallbackCancelled, StateMismatch: m.AuthCallbackStateMismatch(), MissingCode: m.AuthCallbackMissingCode(), MissingToken: m.AuthCallbackMissingToken()}
}
