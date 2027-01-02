// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/backend"
	"crychic/internal/locales"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

func (a *App) sameMatrix(svc backend.Service) func() bool {
	return func() bool { return a != nil && a.matrix == svc }
}

func (a *App) runRootOp(opts kit.ScopedOpOptions) bool {
	return a != nil && kit.RunScopedOp(a.chatRootScope(), opts)
}

// For both Matrix helpers, OnDone observes either outcome after ErrToast or OnOK.
type matrixOp struct {
	Busy            *core.Signal[bool]
	Timeout         time.Duration
	CancelOnDispose bool
	Finally         func()
	Work            func(ctx context.Context, svc backend.Service) error
	ErrToast        func(cx *core.Scope, reason string) string
	OnOK            func()
	OnDone          func(err error)
}

type matrixOpResult[T any] struct {
	Busy            *core.Signal[bool]
	Timeout         time.Duration
	CancelOnDispose bool
	Finally         func()
	Work            func(ctx context.Context, svc backend.Service) (T, error)
	ErrToast        func(cx *core.Scope, reason string) string
	OnOK            func(val T)
	OnDone          func(val T, err error)
}

func (a *App) runMatrixOp(cx *core.Scope, opts matrixOp) bool {
	if opts.Work == nil {
		return false
	}
	return runMatrixOpResult(a, cx, matrixOpResult[struct{}]{
		Busy: opts.Busy, Timeout: opts.Timeout,
		CancelOnDispose: opts.CancelOnDispose, Finally: opts.Finally,
		Work: func(ctx context.Context, svc backend.Service) (struct{}, error) {
			return struct{}{}, opts.Work(ctx, svc)
		},
		ErrToast: opts.ErrToast,
		OnOK: func(struct{}) {
			if opts.OnOK != nil {
				opts.OnOK()
			}
		},
		OnDone: kit.OpDone(opts.OnDone),
	})
}

func runMatrixOpResult[T any](a *App, cx *core.Scope, opts matrixOpResult[T]) bool {
	if a == nil || a.matrix == nil || opts.Work == nil {
		return false
	}
	svc := a.matrix
	return kit.RunScopedOpResult(cx, kit.ScopedOpResultOptions[T]{
		Busy: opts.Busy, Timeout: opts.Timeout,
		CancelOnDispose: opts.CancelOnDispose, Finally: opts.Finally,
		Guard: a.sameMatrix(svc),
		Work:  func(ctx context.Context) (T, error) { return opts.Work(ctx, svc) },
		OnDone: func(val T, err error) {
			if err != nil {
				if opts.ErrToast != nil {
					a.showErrorToast(err, opts.ErrToast(cx, format.MatrixError(locales.For(cx), err)))
				}
			} else if opts.OnOK != nil {
				opts.OnOK(val)
			}
			if opts.OnDone != nil {
				opts.OnDone(val, err)
			}
		},
	})
}

// readThen reads what a dialog or menu is about to show in the background and
// passes it to then, unless op starts again or the account changes first. What
// then opens has its content from its first frame.
func readThen[T any](a *App, op *kit.ScopedOp, read func(ctx context.Context, svc backend.Service) T, then func(val T)) {
	svc := a.matrix
	if svc == nil {
		return
	}
	same := a.sameMatrix(svc)
	kit.StartScopedOp(op, 0,
		func(ctx context.Context) (T, error) { return read(ctx, svc), nil },
		func(val T, _ error) {
			if same() {
				then(val)
			}
		})
}

// rootRead returns the operation in slot, which lives as long as the window.
func (a *App) rootRead(slot **kit.ScopedOp) *kit.ScopedOp {
	if cx := a.chatRootScope(); *slot == nil || (*slot).Scope != cx {
		*slot = kit.NewScopedOp(cx)
	}
	return *slot
}
