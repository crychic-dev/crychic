// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// identityServerBackend is the Matrix side of Identity Server settings and terms.
// *identity.Client implements it; tests replace it.
type identityServerBackend interface {
	IdentityServerState() state.IdentityServerState
	ConnectIdentityServer(ctx context.Context, rawURL, locale string) (string, error)
	AcceptIdentityTerms(ctx context.Context, baseURL string, urls []string) error
	DisconnectIdentityServer(ctx context.Context) error
}

func (a *App) identityServerBackend() identityServerBackend {
	if a.identityServerAPI != nil {
		return a.identityServerAPI
	}
	if a.matrix == nil {
		return nil
	}
	return a.matrix.Identity()
}

// identityDiscoveryBackend is the Matrix side of 3PID lookup, bind and unbind.
// *identity.Client implements it; tests replace it.
type identityDiscoveryBackend interface {
	LookupThreePIDs(ctx context.Context, items []mxmodel.ThreePID, locale string) (map[mxmodel.ThreePID]id.UserID, error)
	LookupThreePID(ctx context.Context, medium mxmodel.ThreePIDMedium, address, locale string) (id.UserID, error)
	RequestIdentityEmailValidation(ctx context.Context, email, locale string) (*mxmodel.ThreePIDValidation, error)
	RequestIdentityPhoneValidation(ctx context.Context, phone, locale string) (*mxmodel.ThreePIDValidation, error)
	SubmitIdentityPhoneCode(ctx context.Context, v *mxmodel.ThreePIDValidation, code, locale string) error
	BindThreePID(ctx context.Context, v *mxmodel.ThreePIDValidation, locale string) error
	UnbindThreePID(ctx context.Context, p mxmodel.ThreePID) error
}

func (a *App) identityDiscoveryBackend() identityDiscoveryBackend {
	if a.identityDiscoveryAPI != nil {
		return a.identityDiscoveryAPI
	}
	if a.matrix == nil {
		return nil
	}
	return a.matrix.Identity()
}

type identityTermsPrompt struct {
	ServerURL  string
	Policies   []mxmodel.IdentityPolicy
	onAccepted func()
}

type identityServerState struct {
	serverInput *core.Signal[string]
	busy        *core.Signal[bool]
	err         *core.Signal[string]
}

func newIdentityServerState(cx *core.Scope) identityServerState {
	return identityServerState{
		serverInput: core.NewSignal(cx, ""),
		busy:        core.NewSignal(cx, false),
		err:         core.NewSignal(cx, ""),
	}
}

func (a *App) hasIdentityServerConfigured() bool {
	cfg := a.identityServerConfig()
	return cfg.Mode == state.IdentityServerConfigured && cfg.BaseURL != ""
}

func (a *App) openIdentityServerSettings(cx *core.Scope) {
	if a.settingsReveal != nil {
		a.settingsReveal.Set(locales.AccountGroupIdentityServer(cx))
	}
	a.openSettingsTab("account")
}

func (a *App) identityServerConfig() state.IdentityServerState {
	if a.identityServerAPI != nil {
		a.observeAccountState()
		return a.identityServerAPI.IdentityServerState()
	}
	return readAccount(a, func(st *state.Store) state.IdentityServerState { return st.IdentityServer })
}

func (a *App) openIdentityTerms(termsErr *mxmodel.IdentityTermsRequiredError, onAccepted func()) {
	if termsErr == nil {
		return
	}
	a.presentIdentityTermsDialog(identityTermsPrompt{
		ServerURL:  termsErr.ServerURL,
		Policies:   termsErr.Policies,
		onAccepted: onAccepted,
	})
}

func (a *App) connectIdentityServer(cx *core.Scope, rawURL string) {
	st := a.identityServer
	backend := a.identityServerBackend()
	if st.busy.GetUntracked() || backend == nil {
		return
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		st.err.Set(locales.ErrIdentityServerInvalidURL(cx))
		return
	}
	locale := i18n.Language(cx)
	st.busy.Set(true)
	st.err.Set("")
	go func() {
		connectedURL, err := backend.ConnectIdentityServer(context.Background(), rawURL, locale)
		// The store already changed, which replaced the row that called this.
		a.postToRoot(func(cx *core.Scope) {
			st.busy.Set(false)
			if err != nil {
				var termsErr *mxmodel.IdentityTermsRequiredError
				if errors.As(err, &termsErr) {
					a.openIdentityTerms(termsErr, func() {
						a.connectIdentityServer(cx, termsErr.ServerURL)
					})
					return
				}
				st.err.Set(a.inlineMatrixError(locales.For(cx), err))
				return
			}
			st.serverInput.Set("")
			a.dismissModal("identity-connect")
			a.NotifyStateChanged()
			a.showToast(locales.AccountIdentityConnected(cx, connectedURL))
		})
	}()
}

func (a *App) disconnectIdentityServer(cx *core.Scope) {
	st := a.identityServer
	backend := a.identityServerBackend()
	if st.busy.GetUntracked() || backend == nil {
		return
	}
	st.busy.Set(true)
	st.err.Set("")
	go func() {
		err := backend.DisconnectIdentityServer(context.Background())
		// The store already changed, which replaced the row that called this.
		a.postToRoot(func(cx *core.Scope) {
			st.busy.Set(false)
			if err != nil {
				st.err.Set(a.inlineMatrixError(locales.For(cx), err))
				return
			}
			a.NotifyStateChanged()
			a.showToast(locales.AccountIdentityDisconnected(cx))
		})
	}()
}

func (a *App) identityServerGroup(cx *core.Scope) core.Node {
	st := a.identityServer

	return core.View{
		Style: core.Style{Gap: kit.Pt(cx, 4)},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				cfg := a.identityServerConfig()
				var rows []core.Node
				if cfg.Mode == state.IdentityServerConfigured && cfg.BaseURL != "" {
					baseURL := cfg.BaseURL
					rows = append(rows, kit.MonoActionRow(
						cx,
						func() string { return locales.AccountIdentityConnectedLabel(cx) },
						func() string { return baseURL },
						kit.WithTestID(
							kit.CompactButtonBusy(
								cx,
								func() string { return locales.AccountIdentityDisconnect(cx) },
								kit.ButtonDestructive,
								nil,
								st.busy.Get,
								func() { a.disconnectIdentityServer(cx) },
							),
							"identity-server-disconnect",
						),
						nil,
					))
				} else {
					if cfg.SuggestedURL != "" {
						suggested := cfg.SuggestedURL
						rows = append(rows, kit.MonoActionRow(
							cx,
							func() string { return locales.AccountIdentitySuggested(cx) },
							func() string { return suggested },
							kit.WithTestID(
								kit.CompactButtonBusy(
									cx,
									func() string { return locales.AccountIdentityUseSuggested(cx) },
									kit.ButtonRegular,
									st.busy.Get,
									func() bool { return false },
									func() { a.connectIdentityServer(cx, suggested) },
								),
								"identity-server-use-suggested",
							),
							nil,
						))
					}
					rows = append(rows, kit.WithTestID(
						kit.ActionRow(
							cx,
							func() string { return locales.AccountIdentityConnectTitle(cx) },
							nil,
							kit.ChevronIcon(cx),
							func() {
								st.err.Set("")
								a.openIdentityConnectDialog()
							},
						),
						"identity-server-open-connect",
					))
				}
				return kit.PreferencesGroup(
					cx,
					func() string { return locales.AccountGroupIdentityServer(cx) },
					func() string { return locales.AccountIdentityServerDesc(cx) },
					rows...,
				)
			}),
			core.Show{
				When: func() bool { return !a.hasModal("identity-connect") && st.err.Get() != "" },
				Then: func(cx *core.Scope) core.Node { return kit.InlineError(cx, st.err) },
			},
		},
	}
}

func (a *App) openIdentityConnectDialog() {
	presentPopup(a, "identity-connect", struct{}{}, func(cx *core.Scope, _ func() struct{}, dismiss func()) adwPopupSpec {
		st := a.identityServer

		closePopup := func() {
			if st.busy.Get() {
				return
			}
			st.serverInput.Set("")
			st.err.Set("")
			dismiss()
		}
		submit := func() {
			a.connectIdentityServer(cx, st.serverInput.GetUntracked())
		}

		return adwPopupSpec{
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					closePopup()
				}
			},
			TitleFunc: func() string { return locales.AccountIdentityConnectTitle(cx) },
			Width:     a.uiPt(420),
			Body: []core.Node{
				core.View{
					Style: core.Style{Padding: core.Edges{Left: a.uiPt(20), Right: a.uiPt(20), Top: a.uiPt(16), Bottom: a.uiPt(8)}, Gap: a.uiPt(12)},
					Children: []core.Node{
						core.Text{
							ContentFunc: func() string { return locales.AccountIdentityServerDesc(cx) },
							Style:       core.Style{FontSize: a.uiPt(13), Color: theme.ColorTextMuted},
						},
						kit.BoxedList(cx,
							kit.WithTestID(
								kit.EntryRow(
									cx,
									func() string { return locales.AccountIdentityAddress(cx) },
									func() string { return "vector.im" },
									st.serverInput,
									false,
									submit,
								),
								"identity-server-entry",
							),
						),
						kit.InlineError(cx, st.err),
					},
				},
			},
			Footer: []core.Node{
				kit.CompactButton(cx, func() string { return locales.CommonCancel(cx) }, kit.ButtonRegular, closePopup),
				kit.WithTestID(
					kit.CompactButtonBusy(
						cx,
						func() string { return locales.AccountIdentityConnect(cx) },
						kit.ButtonSuggested,
						func() bool { return strings.TrimSpace(st.serverInput.Get()) == "" },
						st.busy.Get,
						submit,
					),
					"identity-server-connect",
				),
			},
		}
	})
}

func (a *App) presentIdentityTermsDialog(initial identityTermsPrompt) {
	presentActionPopup(a, "identity-terms", initial, func(ctl *actionPopupCtl[identityTermsPrompt]) actionPopupSpec {
		cx := ctl.Cx
		return actionPopupSpec{
			Title:          func() string { return locales.IdentityTermsTitle(cx) },
			Width:          kit.Pt(cx, 440),
			Padding:        core.Edges{Left: kit.Pt(cx, 20), Right: kit.Pt(cx, 20), Top: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 8)},
			Gap:            kit.Pt(cx, 12),
			AllowCloseBusy: true,
			Body: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					prompt := ctl.Target()
					rows := make([]core.Node, 0, len(prompt.Policies))
					for _, item := range prompt.Policies {
						p := item
						name := p.Name
						if name == "" {
							name = p.ID
						}
						policyURL := p.URL
						rows = append(rows, kit.MonoActionRow(
							cx,
							func() string { return name },
							func() string { return policyURL },
							kit.ExternalLinkIcon(cx),
							func() { cx.OpenURL(policyURL, nil) },
						))
					}
					return core.View{
						Style: core.Style{Gap: kit.Pt(cx, 12)},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return locales.IdentityTermsDesc(cx, prompt.ServerURL) },
								Style:       core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextMuted},
							},
							kit.BoxedList(cx, rows...),
						},
					}
				}),
			},
			ConfirmLabel:  func() string { return locales.IdentityTermsAgree(cx) },
			ConfirmStyle:  kit.ButtonSuggested,
			ConfirmTestID: "identity-terms-agree",
			Prepare: func() (func(context.Context) error, func()) {
				prompt, backend := ctl.Target(), a.identityServerBackend()
				if backend == nil {
					return nil, nil
				}
				urls := make([]string, 0, len(prompt.Policies))
				for _, p := range prompt.Policies {
					if p.URL != "" {
						urls = append(urls, p.URL)
					}
				}
				return func(ctx context.Context) error {
						return backend.AcceptIdentityTerms(ctx, prompt.ServerURL, urls)
					}, func() {
						if prompt.onAccepted != nil {
							prompt.onAccepted()
						}
					}
			},
		}
	})
}
