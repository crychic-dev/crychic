// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/ui/login"

	"crychic/internal/localsecurity"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// ensureLoginSession returns the session to sign in with, or nil after telling
// the login page why there is none. It blocks, so call it off the UI thread.
func (a *App) ensureLoginSession() *backend.Session {
	pending, err := a.accounts.EnsureLoginSession(context.Background())
	a.postToRoot(func(*core.Scope) { a.SetLoginSessionError(err) })
	return pending
}

// SetLoginSessionError makes the login page show err in place of the
// homeserver list; nil brings the list back. UI thread only.
func (a *App) SetLoginSessionError(err error) { a.loginSessionErr.Set(err) }

// loginUnavailableView explains why nobody can sign in. When only encryption
// is in the way, the user may turn it off: nothing does that on its own.
func (a *App) loginUnavailableView(cx *core.Scope) core.Node {
	retrying := core.NewSignal(cx, false)
	turningOff := core.NewSignal(cx, false)
	errMsg := core.NewSignal(cx, "")
	needsStorage := func() bool {
		return errors.Is(a.loginSessionErr.Get(), localsecurity.ErrDatabaseEncryptionUnavailable)
	}
	prepare := func(busy *core.Signal[bool], before func() error) {
		if retrying.GetUntracked() || turningOff.GetUntracked() {
			return
		}
		busy.Set(true)
		errMsg.Set("")
		go func() {
			err := before()
			var pending *backend.Session
			if err == nil {
				pending = a.ensureLoginSession()
			}
			a.postToRoot(func(rootCx *core.Scope) {
				busy.Set(false)
				if err != nil {
					errMsg.Set(locales.SettingsSecurityLocalEncryptionErrGeneric(rootCx))
				}
				a.activateLoginSession(pending)
			})
		}()
	}
	return core.View{
		Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 16)},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					if needsStorage() {
						return locales.SettingsSecurityLocalEncryptionUnavailable(cx)
					}
					return locales.LoginUnavailableTitle(cx)
				},
				Style: core.Style{FontSize: kit.Pt(cx, 20), FontWeight: core.FontWeightBold, TextAlign: core.TextAlignCenter, Color: theme.ColorText},
			},
			core.Text{
				ContentFunc: func() string {
					if needsStorage() {
						return locales.LoginEncryptionUnavailableDesc(cx)
					}
					if err := a.loginSessionErr.Get(); err != nil {
						return a.inlineMatrixError(locales.For(cx), err)
					}
					return ""
				},
				Style: core.Style{FontSize: kit.Pt(cx, 13.5), LineHeight: kit.Pt(cx, 20), TextAlign: core.TextAlignCenter, Color: theme.ColorTextSecondary},
			},
			kit.InlineError(cx, errMsg),
			kit.PillButtonBusy(cx, func() string { return locales.CommonRetry(cx) }, kit.ButtonSuggested, retrying.Get, func() {
				prepare(retrying, func() error { return nil })
			}),
			core.Show{
				// With accounts left, turning encryption off would decrypt them.
				When: func() bool { return needsStorage() && a.accounts.AccountCount() == 0 },
				Then: func(cx *core.Scope) core.Node {
					return kit.PillButtonBusy(cx, func() string { return locales.LoginTurnOffEncryption(cx) }, kit.ButtonRegular, turningOff.Get, func() {
						prepare(turningOff, func() error { return a.accounts.SetDatabaseEncryption(context.Background(), false) })
					})
				},
			},
		},
	}
}

func (a *App) loginView(cx *core.Scope) core.Node {
	return login.View(cx, a.loginHost())
}

func (a *App) loginHost() login.Host {
	return login.Host{
		Service:        a.authService,
		Store:          a.authStore,
		ObserveAccount: a.observeAccountState,
		Prefs:          a.prefsStore,
		Adding:         a.addingAccount,
		CancelAdding:   func() { a.cancelAddAccount(nil) },
		SessionErr:     a.loginSessionErr,
		Unavailable:    a.loginUnavailableView,
		Verification:   func(cx *core.Scope) *core.Memo[state.Verification] { return a.verificationMemoFor(cx, a.authStore) },
		VerifyDevice:   a.verifyDeviceStep,
		Step:           a.verificationStep,
		Backdrop:       func(cx *core.Scope) core.Node { return setupBackdrop(cx, a.roles) },
		BarBack:        a.barBack,
		BarHoldsBack:   func() bool { return a.verticalBar.holdsBack() },
		ToggleTheme:    a.toggleTheme,
		OpenProxy:      a.openLoginProxy,
		Browser:        a.authBrowser,
		QRCode: func(cx *core.Scope, data []byte, label func() string, maxSide core.Points) core.Node {
			return a.qrCodeView(cx, data, label, maxSide, nil)
		},
		ErrorText:          func(cx *core.Scope, err error) string { return a.inlineMatrixError(locales.For(cx), err) },
		Toast:              func(text string) { a.showToast(text) },
		UsernameCheckDelay: a.registerAvailDebounce,
	}
}
