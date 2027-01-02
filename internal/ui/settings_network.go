// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"net/url"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/netproxy"
	"crychic/internal/secretstore"
	"crychic/internal/state"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/proxyform"
)

// SetProxySecrets binds the protected secret store used for proxy credentials.
func (a *App) SetProxySecrets(store secretstore.Store) { a.proxySecrets = store }

func accountHomeserverURL(st *state.Store) string { return st.Account.HomeserverURL }

func (a *App) effectiveProxyRoute() netproxy.EffectiveRoute {
	if a.proxyRouteRev != nil {
		_ = a.proxyRouteRev.Get()
	}
	if a.proxyPrefs != nil {
		_ = a.proxyPrefs.Get()
	}
	if a.matrix != nil {
		a.observeAccountState()
		return a.matrix.EffectiveProxyRoute()
	}
	return netproxy.Default().EffectiveRoute(readAccount(a, accountHomeserverURL))
}

func (a *App) proxySecretStore() secretstore.Store {
	if a.proxySecrets != nil {
		return a.proxySecrets
	}
	return a.translationSecrets
}

func (a *App) openLoginProxy(target string) {
	if a.loginProxyTarget != nil {
		a.loginProxyTarget.Set(strings.TrimSpace(target))
	}
	if a.loginProxyOpen != nil {
		a.loginProxyOpen.Set(true)
	}
}

func (a *App) proxyTestTargetURL(explicit string) string {
	raw := strings.TrimSpace(explicit)
	if raw == "" {
		raw = strings.TrimSpace(readAccount(a, accountHomeserverURL))
	}
	if raw == "" {
		return "https://matrix.org/_matrix/client/versions"
	}
	if strings.HasPrefix(raw, "@") {
		if _, domain, err := id.UserID(raw).Parse(); err == nil && domain != "" {
			raw = domain
		}
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "https://matrix.org/_matrix/client/versions"
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/_matrix/client/versions") {
		u.Path += "/_matrix/client/versions"
	}
	return u.String()
}

func (a *App) loginProxyDialog(cx *core.Scope, onClosed func()) core.Node {
	// Reopening during exit reuses the popup, but must discard the previous credential draft.
	formRev := core.NewSignal(cx, uint64(0))
	core.Watch(cx, a.loginProxyOpen.Get, func(open bool) {
		if open {
			formRev.Update(func(n uint64) uint64 { return n + 1 })
		}
	})
	return a.adwPopup(cx, kit.PopupSpec{
		Open:     a.loginProxyOpen.Get,
		OnClosed: onClosed,
		OnOpenChange: func(open bool, _ base.Reason) {
			a.loginProxyOpen.Set(open)
		},
		TitleFunc: func() string { return locales.NetworkProxyGroup(cx) },
		Width:     kit.Pt(cx, 480),
		Height:    kit.Pt(cx, 520),
		Body: []core.Node{
			core.Scroll{
				Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.Edges{Left: kit.Pt(cx, 20), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 20), Bottom: kit.Pt(cx, 20)}, Gap: kit.Pt(cx, 18)},
						Children: []core.Node{
							core.Dynamic(func(cx *core.Scope) core.Node {
								_ = formRev.Get()
								return proxyform.Form(cx, a.proxyHost(), a.loginProxyTarget.GetUntracked, false)
							}),
						},
					},
				},
			},
		},
	})
}

func (a *App) reconnectForProxy() {
	var apply func()
	if a.accounts != nil {
		apply = a.accounts.ApplyNetworkProxy
	} else if a.matrix != nil {
		apply = a.matrix.ApplyNetworkProxy
	} else {
		return
	}
	a.runRootOp(kit.ScopedOpOptions{Work: func(context.Context) error {
		apply()
		return nil
	}})
}

func (a *App) applyProxy(next config.ProxyPrefs, activePassword string) {
	a.proxyApplied = next.Clone()
	netproxy.Default().Apply(next, activePassword)
	a.reconnectForProxy()
	if a.proxyRouteRev != nil {
		a.proxyRouteRev.Update(func(n uint64) uint64 { return n + 1 })
	}
	a.notifyServiceChanged()
}

func (a *App) proxyHost() proxyform.Host {
	host := proxyform.Host{
		Saved: func() config.ProxyPrefs {
			if a.proxyPrefs != nil {
				return a.proxyPrefs.GetUntracked().Clone()
			}
			if a.prefsStore != nil {
				return a.prefsStore.Get().Proxy
			}
			return config.ProxyPrefs{}
		},
		Saving:    a.proxySaving,
		Secrets:   a.proxySecretStore,
		SaveScope: a.chatRootScope,
		Save: func(next config.ProxyPrefs, password string) {
			// Apply first so the preference watcher sees the new route in place.
			a.applyProxy(next, password)
			a.savePrefs(func(p *config.Preferences) { p.Proxy = next.Clone() })
		},
		SystemRefreshed: func(changed, inUse bool) {
			if inUse {
				a.reconnectForProxy()
			}
			if a.proxyRouteRev != nil {
				a.proxyRouteRev.Update(func(n uint64) uint64 { return n + 1 })
			}
			if changed {
				a.notifyServiceChanged()
			}
		},
		ObserveRoute: func() {
			if a.proxyRouteRev != nil {
				_ = a.proxyRouteRev.Get()
			}
		},
		TestTarget: a.proxyTestTargetURL,
		Test: func(ctx context.Context, prefs config.ProxyPrefs, password, target string) netproxy.TestResult {
			return netproxy.TestConnection(ctx, prefs, password, target)
		},
		SameAccount: func() func() bool { return a.sameMatrix(a.matrix) },
	}
	if a.proxyPrefs != nil {
		host.Changes = a.proxyPrefs.Get
	}
	if a.testProxyConnFn != nil {
		host.Test = a.testProxyConnFn
	}
	return host
}
