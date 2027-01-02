// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package proxyform

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/netproxy"
	"crychic/internal/secretstore"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// SystemDetectable reports whether the system's proxy settings can be read.
var SystemDetectable = netproxy.SystemDetectable

func proxyModeLabel(cx *core.Scope, mode config.ProxyMode) string {
	switch mode {
	case config.ProxyModeManual:
		return locales.NetworkProxyModeManual(cx)
	case config.ProxyModeOff:
		return locales.NetworkProxyModeOff(cx)
	default:
		return locales.NetworkProxyModeSystem(cx)
	}
}

func proxySchemeLabel(scheme config.ProxyScheme) string {
	switch scheme {
	case config.ProxySchemeHTTPS:
		return "HTTPS"
	case config.ProxySchemeSOCKS5:
		return "SOCKS5"
	default:
		return "HTTP"
	}
}

func proxySourceLabel(cx *core.Scope, src netproxy.Source) string {
	switch src {
	case netproxy.SourceEnv:
		return locales.NetworkProxySourceEnv(cx)
	case netproxy.SourceSystem:
		return locales.NetworkProxySourceSystem(cx)
	default:
		return ""
	}
}

func formatProxyEndpoint(route netproxy.EffectiveRoute) string {
	scheme := strings.ToUpper(strings.TrimSpace(route.Scheme))
	if scheme == "SOCKS5H" {
		scheme = "SOCKS5"
	}
	if scheme == "" {
		return route.Host
	}
	return scheme + " " + route.Host
}

func formatSystemProxySummary(cx *core.Scope, route netproxy.EffectiveRoute) string {
	if route.PAC && route.Direct {
		return locales.NetworkProxyPACUnsupported(cx)
	}
	if route.Direct {
		return locales.NetworkProxyNoneDetected(cx)
	}
	endpoint := formatProxyEndpoint(route)
	if src := proxySourceLabel(cx, route.Source); src != "" {
		return locales.NetworkProxySummaryWithSource(cx, endpoint, src)
	}
	return endpoint
}

func RouteSummary(cx *core.Scope, route netproxy.EffectiveRoute) string {
	if route.PAC && route.Direct {
		return locales.NetworkProxyPACUnsupported(cx)
	}
	if route.Bypassed {
		return locales.NetworkProxyBypassed(cx)
	}
	if route.Direct {
		return locales.NetworkProxyDirect(cx)
	}
	endpoint := formatProxyEndpoint(route)
	if route.Mode == config.ProxyModeSystem {
		if src := proxySourceLabel(cx, route.Source); src != "" {
			return locales.NetworkProxySummaryWithSource(cx, endpoint, src)
		}
	}
	return endpoint
}

func formatProxyTestLatency(d time.Duration) string {
	ms := math.Max(float64(d)/float64(time.Millisecond), 1)
	return format.Latency(ms)
}

type proxyRequest struct {
	prefs         config.ProxyPrefs
	password      string
	clearPassword bool
}

// Testing a draft can read a saved password, but only Apply may change it.
func (r proxyRequest) resolvePassword(store secretstore.Store, save bool) (proxyRequest, error) {
	if r.prefs.Mode != config.ProxyModeManual {
		return r, nil
	}
	if strings.ContainsAny(r.password, "\r\n") {
		return proxyRequest{}, errors.New("invalid proxy password")
	}
	if !save && (r.password != "" || r.clearPassword) {
		return r, nil
	}
	if r.password == "" && r.prefs.CredentialID == "" {
		return r, nil
	}
	if store == nil {
		return proxyRequest{}, errors.New("proxy credential store unavailable")
	}
	var err error
	switch {
	case r.password != "":
		if r.prefs.CredentialID == "" {
			r.prefs.CredentialID = config.ProxyCredentialID
		}
		err = store.Set(r.prefs.CredentialID, r.password)
	case r.clearPassword:
		err = store.Delete(r.prefs.CredentialID)
		r.prefs.CredentialID = ""
	default:
		r.password, _, err = store.Get(r.prefs.CredentialID)
	}
	return r, err
}

// Host is what the form needs from the window.
type Host struct {
	// Saved returns the proxy in use. Changes follows it, and may be nil.
	Saved   func() config.ProxyPrefs
	Changes func() config.ProxyPrefs
	// Saving is shared by every form, since each changes the same setting.
	Saving  *core.Signal[bool]
	Secrets func() secretstore.Store
	// SaveScope outlives the form, so that closing it does not stop a save.
	SaveScope func() *core.Scope
	Save      func(next config.ProxyPrefs, password string)
	// SystemRefreshed says that the system's proxy was read again. inUse is set
	// when it changed and the account connects through it.
	SystemRefreshed func(changed, inUse bool)
	// ObserveRoute subscribes the caller to the route in use.
	ObserveRoute func()
	// TestTarget is the URL a test connects to, by default at the homeserver.
	TestTarget func(explicit string) string
	Test       func(ctx context.Context, prefs config.ProxyPrefs, password, target string) netproxy.TestResult
	// SameAccount returns whether the account is still the one it is now.
	SameAccount func() func() bool
}

// Form edits the proxy. targetURL may be nil.
func Form(cx *core.Scope, win Host, targetURL func() string, showGroupTitle bool) core.Node {
	initial := win.Saved()
	initScheme := initial.Scheme
	if initScheme == "" {
		initScheme = config.ProxySchemeHTTP
	}
	initPort := ""
	if initial.Port > 0 {
		initPort = strconv.Itoa(initial.Port)
	}

	saved := core.NewSignalFunc(cx, initial, nil)
	mode := core.NewSignal(cx, initial.Mode)
	scheme := core.NewSignal(cx, initScheme)
	host := core.NewSignal(cx, initial.Host)
	port := core.NewSignal(cx, initPort)
	username := core.NewSignal(cx, initial.Username)
	password := core.NewSignal(cx, "")
	hasSavedPassword := core.NewSignal(cx, initial.CredentialID != "")
	clearSavedPassword := core.NewSignal(cx, false)
	bypass := core.NewSignal(cx, config.FormatBypassList(initial.Bypass))

	testing := core.NewSignal(cx, false)
	refreshingSystem := core.NewSignal(cx, false)
	statusKind := core.NewSignal(cx, "")
	statusLatency := core.NewSignal(cx, "")

	testOp := kit.NewScopedOp(cx)
	saving := win.Saving
	busy := func() bool { return testing.Get() || saving.Get() }
	invalidate := func() {
		testOp.Cancel()
		testing.Set(false)
		statusKind.Set("")
		statusLatency.Set("")
	}

	type proxyDraft struct {
		mode                                   config.ProxyMode
		scheme                                 config.ProxyScheme
		host, port, username, password, bypass string
		clearSavedPassword                     bool
	}
	readDraft := func() proxyDraft {
		return proxyDraft{
			mode: mode.Get(), scheme: scheme.Get(), host: host.Get(), port: port.Get(),
			username: username.Get(), password: password.Get(), bypass: bypass.Get(), clearSavedPassword: clearSavedPassword.Get(),
		}
	}
	core.Watch(cx, readDraft, func(d proxyDraft) {
		if d.password != "" {
			clearSavedPassword.Set(false)
		}
		invalidate()
	})

	refreshSystem := func() {
		router := netproxy.Default()
		kit.RunScopedOpResult(cx, kit.ScopedOpResultOptions[bool]{
			Busy:            refreshingSystem,
			Timeout:         3 * time.Second,
			CancelOnDispose: true,
			Work:            func(ctx context.Context) (bool, error) { return router.RefreshSystem(ctx), nil },
			OnDone: func(changed bool, _ error) {
				win.SystemRefreshed(changed, changed && saved.GetUntracked().Mode == config.ProxyModeSystem)
			},
		})
	}

	// Refresh detected OS/env proxy once when opening the form.
	cx.Post(refreshSystem)

	hasChanges := func() bool {
		base := saved.Get()
		curMode := mode.Get()
		if curMode != base.Mode {
			return true
		}
		if curMode != config.ProxyModeManual {
			return false
		}
		if scheme.Get() != base.Scheme {
			return true
		}
		if strings.TrimSpace(host.Get()) != base.Host {
			return true
		}
		basePort := ""
		if base.Port > 0 {
			basePort = strconv.Itoa(base.Port)
		}
		if strings.TrimSpace(port.Get()) != basePort {
			return true
		}
		if strings.TrimSpace(username.Get()) != base.Username {
			return true
		}
		if password.Get() != "" || clearSavedPassword.Get() {
			return true
		}
		return !slices.Equal(config.ParseBypassList(bypass.Get()), base.Bypass)
	}

	setSaved := func(next config.ProxyPrefs, updateDraft bool) {
		saved.Set(next.Clone())
		hasSavedPassword.Set(next.CredentialID != "")
		if !updateDraft {
			return
		}
		mode.Set(next.Mode)
		if next.Mode == config.ProxyModeManual {
			scheme.Set(next.Scheme)
			host.Set(next.Host)
			port.Set(strconv.Itoa(next.Port))
			username.Set(next.Username)
			bypass.Set(config.FormatBypassList(next.Bypass))
		}
		clearSavedPassword.Set(false)
		password.Set("")
	}
	// A save started in another form can finish after this one opens.
	if win.Changes != nil {
		core.WatchFunc(cx, win.Changes, config.ProxyPrefs.Equal, func(next config.ProxyPrefs) {
			if !next.Equal(saved.GetUntracked()) {
				setSaved(next, !hasChanges())
			}
		})
	}

	request := func(d proxyDraft) (proxyRequest, bool) {
		if d.mode != config.ProxyModeManual {
			return proxyRequest{prefs: config.ProxyPrefs{Mode: d.mode}}, true
		}
		p := saved.GetUntracked().Clone()
		p.Mode = d.mode
		p.Scheme = d.scheme
		p.Host = strings.TrimSpace(d.host)
		portNum, err := strconv.Atoi(strings.TrimSpace(d.port))
		p.Port = portNum
		p.Username = strings.TrimSpace(d.username)
		p.Bypass = config.ParseBypassList(d.bypass)
		if err != nil || p.Validate() != nil {
			statusKind.Set("invalid")
			return proxyRequest{}, false
		}
		return proxyRequest{prefs: p, password: d.password, clearPassword: d.clearSavedPassword}, true
	}

	apply := func() {
		if cx.Disposed() || testing.GetUntracked() || saving.GetUntracked() {
			return
		}
		draft := core.Untracked(cx, readDraft)
		req, ok := request(draft)
		if !ok {
			return
		}
		if draft.mode != config.ProxyModeManual {
			// Preserve manual fields when switching to system or off.
			base := saved.GetUntracked().Clone()
			base.Mode = draft.mode
			if base.Validate() == nil {
				req.prefs = base
			}
		}
		secrets := win.Secrets()
		if kit.RunScopedOpResult(win.SaveScope(), kit.ScopedOpResultOptions[proxyRequest]{
			Work: func(context.Context) (proxyRequest, error) { return req.resolvePassword(secrets, true) },
			OnDone: func(res proxyRequest, err error) {
				defer saving.Set(false)
				if err != nil {
					if !cx.Disposed() && core.Untracked(cx, readDraft) == draft {
						statusKind.Set("credential")
					}
					return
				}
				next := res.prefs
				win.Save(next, res.password)
				if cx.Disposed() {
					return
				}
				unchanged := core.Untracked(cx, readDraft) == draft
				setSaved(next, unchanged)
				if !unchanged {
					return
				}
				applied := core.Untracked(cx, readDraft)
				cx.Post(func() {
					if !busy() && core.Untracked(cx, readDraft) == applied {
						statusKind.Set("applied")
						statusLatency.Set("")
					}
				})
			},
		}) {
			saving.Set(true)
			statusKind.Set("")
		}
	}

	submitManual := func() {
		if hasChanges() {
			apply()
		}
	}

	runTest := func() {
		if cx.Disposed() || testing.GetUntracked() || saving.GetUntracked() {
			return
		}
		req, ok := request(core.Untracked(cx, readDraft))
		if !ok {
			return
		}
		explicitTarget := ""
		if targetURL != nil {
			explicitTarget = targetURL()
		}
		probeTarget := win.TestTarget(explicitTarget)

		testing.Set(true)
		statusKind.Set("")
		statusLatency.Set("")
		secrets := win.Secrets()
		sameAccount := win.SameAccount()
		kit.StartScopedOp(testOp, 12*time.Second, func(ctx context.Context) (netproxy.TestResult, error) {
			resolved, err := req.resolvePassword(secrets, false)
			if err != nil {
				return netproxy.TestResult{}, err
			}
			if err := ctx.Err(); err != nil {
				return netproxy.TestResult{}, err
			}
			return win.Test(ctx, resolved.prefs, resolved.password, probeTarget), nil
		}, func(res netproxy.TestResult, err error) {
			testing.Set(false)
			if !sameAccount() {
				return
			}
			if errors.Is(err, context.DeadlineExceeded) {
				statusKind.Set("timeout")
				return
			}
			if err != nil {
				statusKind.Set("credential")
				return
			}
			if res.OK {
				statusLatency.Set(formatProxyTestLatency(res.Latency))
				statusKind.Set("connected")
				return
			}
			switch res.ErrKind {
			case netproxy.TestErrInvalidConfig:
				statusKind.Set("invalid")
			case netproxy.TestErrProxyAuth:
				statusKind.Set("auth")
			case netproxy.TestErrProxyConnect:
				statusKind.Set("connect")
			case netproxy.TestErrTimeout:
				statusKind.Set("timeout")
			case netproxy.TestErrTLS:
				statusKind.Set("tls")
			default:
				statusKind.Set("unreachable")
			}
		})
	}

	selectMode := func(next config.ProxyMode) {
		if next == config.ProxyModeManual {
			if scheme.GetUntracked() == "" {
				scheme.Set(config.ProxySchemeHTTP)
			}
			if strings.TrimSpace(bypass.GetUntracked()) == "" && len(saved.GetUntracked().Bypass) == 0 {
				bypass.Set(config.FormatBypassList(config.DefaultProxyBypass()))
			}
		}
		mode.Set(next)
	}

	// shownMode is the mode the form shows. Where the system's proxy cannot
	// be read, following it connects directly, so it shows as off.
	shownMode := func() config.ProxyMode {
		if m := mode.Get(); m != config.ProxyModeSystem || SystemDetectable {
			return m
		}
		return config.ProxyModeOff
	}
	modeChoices := []config.ProxyMode{
		config.ProxyModeSystem,
		config.ProxyModeManual,
		config.ProxyModeOff,
	}
	if !SystemDetectable {
		modeChoices = modeChoices[1:]
	}
	modeItems := make([]core.Node, 0, len(modeChoices))
	for _, choice := range modeChoices {
		c := choice
		modeItems = append(modeItems, kit.MenuRadioItem(cx,
			nil,
			func() string { return proxyModeLabel(cx, c) },
			func() bool { return shownMode() == c },
			func() { selectMode(c) },
		))
	}

	schemeChoices := []config.ProxyScheme{
		config.ProxySchemeHTTP,
		config.ProxySchemeHTTPS,
		config.ProxySchemeSOCKS5,
	}
	schemeItems := make([]core.Node, 0, len(schemeChoices))
	for _, choice := range schemeChoices {
		c := choice
		schemeItems = append(schemeItems, kit.MenuRadioItem(cx,
			nil,
			func() string { return proxySchemeLabel(c) },
			func() bool { return scheme.Get() == c },
			func() { scheme.Set(c) },
		))
	}

	systemSummary := func() string {
		win.ObserveRoute()
		explicit := ""
		if targetURL != nil {
			explicit = targetURL()
		}
		route := netproxy.Default().EffectiveSystemSummary(win.TestTarget(explicit))
		return formatSystemProxySummary(cx, route)
	}

	systemRefreshSlot := core.View{
		Style: core.Style{
			Width:          core.Pt(kit.Pt(cx, 32)),
			Height:         core.Pt(kit.Pt(cx, 32)),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
		},
		Children: []core.Node{
			core.Show{
				When: refreshingSystem.Get,
				Then: func(*core.Scope) core.Node {
					return nsui.Spinner{Size: kit.Pt(cx, 14), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return kit.Roles(cx).Accent }}
				},
				Else: func(btnCx *core.Scope) core.Node {
					return kit.WithTestID(
						kit.IconButton(btnCx, lucide.RefreshCw, func() string { return locales.NetworkProxyRefresh(btnCx) }, nil, refreshSystem),
						"network-proxy-refresh",
					)
				},
			},
		},
	}

	passwordSuffix := core.Show{
		When: func() bool {
			return hasSavedPassword.Get() && !clearSavedPassword.Get() && password.Get() == ""
		},
		Then: func(btnCx *core.Scope) core.Node {
			return kit.WithTestID(
				kit.IconButton(btnCx, lucide.X, func() string { return locales.NetworkProxyClearPassword(btnCx) }, nil, func() {
					clearSavedPassword.Set(true)
				}),
				"network-proxy-clear-password",
			)
		},
	}

	statusText := func() string {
		if testing.Get() {
			return locales.NetworkProxyTesting(cx)
		}
		switch statusKind.Get() {
		case "applied":
			return locales.NetworkProxyApplied(cx)
		case "connected":
			return locales.NetworkProxyConnected(cx, statusLatency.Get())
		case "invalid":
			return locales.NetworkProxyErrInvalid(cx)
		case "auth":
			return locales.NetworkProxyErrAuth(cx)
		case "connect":
			return locales.NetworkProxyErrConnect(cx)
		case "timeout":
			return locales.NetworkProxyErrTimeout(cx)
		case "tls":
			return locales.NetworkProxyErrTLS(cx)
		case "unreachable":
			return locales.NetworkProxyErrUnreachable(cx)
		case "credential":
			return locales.NetworkProxyErrCredential(cx)
		default:
			return ""
		}
	}

	footer := core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Gap:            kit.Pt(cx, 8),
			MinHeight:      core.Pt(kit.Pt(cx, 34)),
			Padding:        kit.EdgesXY(kit.Pt(cx, 2), kit.Pt(cx, 2)),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        kit.Pt(cx, 6),
					FlexGrow:   1,
					FlexShrink: core.Shrink(1),
					MinWidth:   core.Pt(0),
				},
				Children: []core.Node{
					core.Show{
						When: testing.Get,
						Then: func(*core.Scope) core.Node {
							return nsui.Spinner{Size: kit.Pt(cx, 13), LineWidth: kit.Pt(cx, 1.8), Tint: func() core.Color { return kit.Roles(cx).TextSecondary }}
						},
					},
					core.Text{
						ContentFunc: statusText,
						StyleFunc: func() core.Style {
							p := kit.Roles(cx)
							c := p.TextSecondary
							if !testing.Get() {
								switch statusKind.Get() {
								case "applied", "connected":
									c = p.Success
								case "invalid", "auth", "connect", "timeout", "tls", "unreachable", "credential":
									c = p.Danger
								}
							}
							return core.Style{
								FlexGrow:   1,
								FlexShrink: core.Shrink(1),
								MinWidth:   core.Pt(0),
								FontSize:   kit.Pt(cx, 12.5),
								Color:      c,
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8), FlexShrink: core.NoShrink},
				Children: []core.Node{
					kit.WithTestID(
						kit.CompactButtonDisabled(cx, func() string { return locales.NetworkProxyTest(cx) }, kit.ButtonFlat, busy, runTest),
						"network-proxy-test",
					),
					kit.WithTestID(
						kit.CompactButtonDisabled(cx, func() string { return locales.NetworkProxyApply(cx) }, kit.ButtonSuggested, func() bool {
							return busy() || !hasChanges()
						}, apply),
						"network-proxy-apply",
					),
				},
			},
		},
	}

	var groupTitle func() string
	if showGroupTitle {
		groupTitle = func() string { return locales.NetworkProxyGroup(cx) }
	}

	return core.View{
		Style: core.Style{Gap: kit.Pt(cx, 10)},
		Children: []core.Node{
			kit.PreferencesGroup(cx, groupTitle, nil,
				core.View{
					Children: []core.Node{
						kit.ComboRow(cx,
							func() string { return locales.NetworkProxyMode(cx) },
							func() string { return proxyModeLabel(cx, shownMode()) },
							nil,
							"network-proxy-mode",
							modeItems...,
						),
						core.Show{
							When: func() bool { return shownMode() == config.ProxyModeSystem },
							Then: func(sysCx *core.Scope) core.Node {
								return core.Group{
									kit.Hairline(),
									kit.WithTestID(
										kit.ActionRow(sysCx,
											func() string { return locales.NetworkProxyDetected(sysCx) },
											systemSummary,
											systemRefreshSlot,
											nil,
										),
										"network-proxy-system-row",
									),
								}
							},
						},
						core.Show{
							When: func() bool { return mode.Get() == config.ProxyModeManual },
							Then: func(manCx *core.Scope) core.Node {
								return core.Group{
									kit.Hairline(),
									kit.ComboRow(manCx,
										func() string { return locales.NetworkProxyScheme(manCx) },
										func() string { return proxySchemeLabel(scheme.Get()) },
										nil,
										"network-proxy-scheme",
										schemeItems...,
									),
									kit.Hairline(),
									kit.WithTestID(
										kit.EntryRow(manCx,
											func() string { return locales.NetworkProxyHost(manCx) },
											func() string { return "127.0.0.1" },
											host,
											false,
											submitManual,
										),
										"network-proxy-host",
									),
									kit.Hairline(),
									kit.WithTestID(
										kit.EntryRow(manCx,
											func() string { return locales.NetworkProxyPort(manCx) },
											func() string {
												if scheme.Get() == config.ProxySchemeSOCKS5 {
													return "1080"
												}
												return "7890"
											},
											port,
											false,
											submitManual,
										),
										"network-proxy-port",
									),
									kit.Hairline(),
									kit.WithTestID(
										kit.EntryRow(manCx,
											func() string { return locales.NetworkProxyUsername(manCx) },
											func() string { return locales.TranslationOptionalPlaceholder(manCx) },
											username,
											false,
											submitManual,
										),
										"network-proxy-username",
									),
									kit.Hairline(),
									kit.WithTestID(
										kit.EntryRowWithSuffix(manCx,
											func() string { return locales.NetworkProxyPassword(manCx) },
											func() string {
												if hasSavedPassword.Get() && !clearSavedPassword.Get() {
													return locales.NetworkProxyPasswordSaved(manCx)
												}
												return locales.TranslationOptionalPlaceholder(manCx)
											},
											password,
											true,
											submitManual,
											passwordSuffix,
										),
										"network-proxy-password",
									),
									kit.Hairline(),
									kit.WithTestID(
										kit.EntryRow(manCx,
											func() string { return locales.NetworkProxyBypass(manCx) },
											func() string { return locales.NetworkProxyBypassPlaceholder(manCx) },
											bypass,
											false,
											submitManual,
										),
										"network-proxy-bypass",
									),
								}
							},
						},
					},
				},
			),
			footer,
		},
	}
}
