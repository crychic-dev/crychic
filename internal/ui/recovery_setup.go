// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"strings"

	"crychic/internal/matrix/uia"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxerr"

	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const recoveryKeyFileName = "recovery-key.txt"

// recoveryBackend prepares recovery keys and applies them by the key shown to
// the user. It keeps the secrets behind a key to itself.
type recoveryBackend interface {
	PrepareEncryptionReset() (recoveryKey string, err error)
	ResetEncryption(ctx context.Context, recoveryKey string, auth *uia.Auth) error
	PrepareRecoveryKey() (recoveryKey string, err error)
	ChangeRecoveryKey(ctx context.Context, recoveryKey string) error
	CanChangeRecoveryKey() bool
	DiscardRecovery(recoveryKey string)
}

// recoveryPlan gives the account a recovery key in one way: by resetting
// encryption, or by storing this device's keys under a new key. The setup
// panel shows Key, runs Apply and ends with Discard, and knows nothing else
// about either.
type recoveryPlan struct {
	Key     string
	Apply   func(ctx context.Context, auth *uia.Auth) error
	Discard func()
}

func (a *App) recoveryFor(svc backend.Service) recoveryBackend {
	if a.recoveryAPI != nil {
		return a.recoveryAPI
	}
	if svc == nil {
		return nil
	}
	return svc.Trust()
}

func (a *App) resetEncryptionPlan() (*recoveryPlan, error) {
	return newResetPlan(a.recoveryFor(a.matrix))
}

func (a *App) authResetEncryptionPlan() (*recoveryPlan, error) {
	return newResetPlan(a.recoveryFor(a.authService()))
}

func newResetPlan(b recoveryBackend) (*recoveryPlan, error) {
	if b == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	key, err := b.PrepareEncryptionReset()
	if err != nil {
		return nil, err
	}
	return &recoveryPlan{
		Key:     key,
		Apply:   func(ctx context.Context, auth *uia.Auth) error { return b.ResetEncryption(ctx, key, auth) },
		Discard: func() { b.DiscardRecovery(key) },
	}, nil
}

func (a *App) changeRecoveryKeyPlan() (*recoveryPlan, error) {
	b := a.recoveryFor(a.matrix)
	if b == nil {
		return nil, mxerr.ErrClientUnavailable
	}
	key, err := b.PrepareRecoveryKey()
	if err != nil {
		return nil, err
	}
	return &recoveryPlan{
		Key: key,
		// Storing secrets this device already holds needs no authentication.
		Apply:   func(ctx context.Context, _ *uia.Auth) error { return b.ChangeRecoveryKey(ctx, key) },
		Discard: func() { b.DiscardRecovery(key) },
	}, nil
}

// canChangeRecoveryKey reports whether this device holds every secret a new
// recovery key protects, so it can change the key without a reset.
func (a *App) canChangeRecoveryKey() bool {
	b := a.recoveryFor(a.matrix)
	return b != nil && b.CanChangeRecoveryKey()
}

// recoveryIntro is the first step of the setup panel, which says what the
// user is about to do.
type recoveryIntro struct {
	Title, Description, Action func() string
	Destructive                bool
}

type recoverySetupSpec struct {
	Intro   recoveryIntro
	NewPlan func() (*recoveryPlan, error)
	// HeadingSize is the step title scale: 24pt on the login page, 18pt in
	// a dialog.
	HeadingSize core.Points
	ErrMsg      *core.Signal[string]
	// Busy is true while the panel applies its plan, so a host can keep
	// itself open. Nil keeps it to the panel.
	Busy *core.Signal[bool]
	// CancelLabel names the button that leaves the panel. Nil shows none.
	CancelLabel func() string
	OnCancel    func()
	OnDone      func()
}

type recoveryStep int

const (
	recoveryStepIntro recoveryStep = iota
	recoveryStepKey
	recoveryStepApply
)

// recoverySetupPanel walks the user through creating a recovery key: what
// will happen, the key to save, then applying it with any authentication
// the server asks for.
func (a *App) recoverySetupPanel(cx *core.Scope, spec recoverySetupSpec) core.Node {
	step := core.NewSignal(cx, recoveryStepIntro)
	plan := core.NewSignal[*recoveryPlan](cx, nil)
	discard := func() {
		if p := plan.GetUntracked(); p != nil {
			p.Discard()
		}
	}
	cx.Cleanup(discard)
	busy := spec.Busy
	if busy == nil {
		busy = core.NewSignal(cx, false)
	}
	prompt := newUIAPrompt(cx)
	errMsg := spec.ErrMsg
	showErr := func(err error) { errMsg.Set(a.inlineMatrixError(locales.For(cx), err)) }

	begin := func() {
		p, err := spec.NewPlan()
		if err != nil {
			showErr(err)
			return
		}
		errMsg.Set("")
		discard()
		plan.Set(p)
		step.Set(recoveryStepKey)
	}
	apply := func() {
		p := plan.Get()
		if p == nil || busy.Get() {
			return
		}
		auth, ok := prompt.auth()
		if !ok {
			return
		}
		busy.Set(true)
		errMsg.Set("")
		step.Set(recoveryStepApply)
		go func() {
			err := p.Apply(context.Background(), auth)
			cx.Post(func() {
				busy.Set(false)
				if prompt.handle(cx, err, errMsg) {
					return
				}
				if err != nil {
					showErr(err)
					return
				}
				if spec.OnDone != nil {
					spec.OnDone()
				}
			})
		}()
	}
	copyKey := func() {
		if p := plan.Get(); p != nil {
			cx.SetClipboard(p.Key)
			a.showToast(locales.RecoveryKeyCopied(cx))
		}
	}
	saveKey := func() {
		p := plan.Get()
		if p == nil {
			return
		}
		cx.SaveFile(core.SaveOptions{Name: recoveryKeyFileName, MIME: "text/plain", Data: []byte(p.Key + "\n")}, func(saved bool, path string, err error) {
			switch {
			case err != nil:
				showErr(err)
			case saved:
				a.showToast(locales.DlSavedToast(cx, savedToastName(path, recoveryKeyFileName)))
			}
		})
	}
	cancel := func(actions []core.Node) []core.Node {
		if spec.CancelLabel == nil {
			return actions
		}
		return append(actions, kit.CompactButton(cx, spec.CancelLabel, kit.ButtonFlat, func() {
			if !busy.Get() && spec.OnCancel != nil {
				spec.OnCancel()
			}
		}))
	}

	return core.Dynamic(func(cx *core.Scope) core.Node {
		switch step.Get() {
		case recoveryStepKey:
			return a.verificationStep(cx, func() string { return locales.RecoveryKeyTitle(cx) }, spec.HeadingSize,
				func() string { return locales.RecoveryKeyDesc(cx) },
				a.recoveryKeyView(cx, plan.GetUntracked().Key, copyKey, saveKey),
				cancel([]core.Node{
					kit.WithTestID(kit.PillButton(cx, func() string { return locales.CommonContinue(cx) }, kit.ButtonSuggested, apply), "recovery-continue"),
				})...,
			)
		case recoveryStepApply:
			return core.Dynamic(func(cx *core.Scope) core.Node {
				switch {
				case prompt.need.Get() != nil:
					return a.verificationStep(cx, func() string { return locales.RecoveryConfirmTitle(cx) }, spec.HeadingSize,
						func() string { return locales.RecoveryConfirmDesc(cx) },
						a.uiaPromptView(cx, prompt, nil, apply),
						cancel([]core.Node{
							kit.WithTestID(kit.PillButton(cx, func() string { return locales.CommonContinue(cx) }, kit.ButtonSuggested, apply), "recovery-continue"),
						})...,
					)
				case busy.Get():
					return a.verificationStep(cx, func() string { return locales.RecoveryApplyingTitle(cx) }, spec.HeadingSize,
						func() string { return locales.RecoveryApplyingDesc(cx) },
						a.verificationSpinner(),
					)
				}
				return a.verificationStep(cx, func() string { return locales.RecoveryFailedTitle(cx) }, spec.HeadingSize,
					func() string { return locales.RecoveryFailedDesc(cx) },
					nil,
					cancel([]core.Node{
						kit.WithTestID(kit.PillButton(cx, func() string { return locales.RecoveryTryAgain(cx) }, kit.ButtonSuggested, apply), "recovery-continue"),
					})...,
				)
			})
		}
		kind := kit.ButtonSuggested
		if spec.Intro.Destructive {
			kind = kit.ButtonDestructive
		}
		return a.verificationStep(cx, spec.Intro.Title, spec.HeadingSize, spec.Intro.Description, nil,
			cancel([]core.Node{
				kit.WithTestID(kit.PillButton(cx, spec.Intro.Action, kind, begin), "recovery-begin"),
			})...,
		)
	})
}

// recoveryKeyLines breaks key into lines of six groups, so it never wraps
// inside a group.
func recoveryKeyLines(key string) string {
	groups := strings.Fields(key)
	var b strings.Builder
	for i, g := range groups {
		switch {
		case i == 0:
		case i%6 == 0:
			b.WriteByte('\n')
		default:
			b.WriteByte(' ')
		}
		b.WriteString(g)
	}
	return b.String()
}

// recoveryKeyView shows key in a card the user can select from, with
// buttons to copy it or save it to a file.
func (a *App) recoveryKeyView(cx *core.Scope, key string, copyKey, saveKey func()) core.Node {
	return core.View{
		Style: core.Style{Gap: kit.Pt(cx, 10)},
		Children: []core.Node{
			core.View{
				TestID: "recovery-key",
				Style: core.Style{
					Background:   theme.ColorCard,
					CornerRadius: kit.Pt(cx, 12),
					Padding:      core.All(kit.Pt(cx, 14)),
					AlignItems:   core.AlignCenter,
				},
				Children: []core.Node{
					core.Text{
						Content:    recoveryKeyLines(key),
						Selectable: core.SelectableOn,
						StyleFunc: func() core.Style {
							return core.Style{FontFamily: a.effectiveMonoFontFamily(), FontSize: kit.Pt(cx, 15), LineHeight: kit.Pt(cx, 22), Color: a.roles().Text, TextAlign: core.TextAlignCenter}
						},
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyCenter, Gap: kit.Pt(cx, 8)},
				Children: []core.Node{
					kit.CompactButton(cx, func() string { return locales.RecoveryKeyCopy(cx) }, kit.ButtonRegular, copyKey),
					kit.CompactButton(cx, func() string { return locales.RecoveryKeySave(cx) }, kit.ButtonRegular, saveKey),
				},
			},
		},
	}
}
