// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package login is the page that signs in to an account or registers one, and
// then verifies the session.
package login

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/backend"
	"crychic/internal/config"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/state"
)

// Host is what the page needs from the window that shows it.
type Host struct {
	// Service and Store belong to the account that is signing in.
	Service func() backend.Service
	Store   func() *state.Store
	// ObserveAccount subscribes the caller to the account's state.
	ObserveAccount func()
	// Prefs remembers the homeserver. It may be nil.
	Prefs *config.PrefsStore

	// Adding says that the page adds an account beside another.
	Adding       *core.Signal[bool]
	CancelAdding func()
	// SessionErr is why there is nothing to sign in to. Unavailable explains it.
	SessionErr  *core.Signal[error]
	Unavailable func(cx *core.Scope) core.Node

	Verification func(cx *core.Scope) *core.Memo[state.Verification]
	VerifyDevice func(
		cx *core.Scope,
		verification *core.Memo[state.Verification],
		mode *core.Signal[VerifyMode],
		recoveryKey *core.Signal[string],
		busy, resetBusy *core.Signal[bool],
		errMsg *core.Signal[string],
		submitRecoveryKey, chooseVerification func(),
	) core.Node
	// Step lays out one step of the page.
	Step func(cx *core.Scope, title func() string, headingSize core.Points, description func() string, body core.Node, actions ...core.Node) core.Node

	Backdrop func(cx *core.Scope) core.Node
	// BarBack shows a back button in the vertical bar while BarHoldsBack.
	BarBack      func(when func() bool, label func() string, back func()) core.Node
	BarHoldsBack func() bool
	ToggleTheme  func(cx *core.Scope)
	OpenProxy    func(target string)
	Browser      func(cx *core.Scope) mxmodel.AuthBrowser
	QRCode       func(cx *core.Scope, data []byte, label func() string, maxSide core.Points) core.Node
	ErrorText    func(cx *core.Scope, err error) string
	Toast        func(text string)

	// UsernameCheckDelay overrides how long typing must pause before the user
	// name is checked.
	UsernameCheckDelay time.Duration
}

// VerifyMode is the way the user chose to verify an unverified device.
type VerifyMode int

const (
	VerifyChoose VerifyMode = iota
	VerifyRecoveryKey
	VerifyReset
)
