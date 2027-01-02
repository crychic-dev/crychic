// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"crychic/internal/matrix"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/ui/kit"
)

// Wait for the worker with synctest.Wait, then deliver posted results separately
// with app.Settle so cancellation can also be tested between those steps.
func testScopedOp(t *testing.T, check func(t *testing.T, cx *core.Scope, app *nsgotest.App)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		var owner *core.Scope
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			owner = cx.Child()
			return core.View{}
		})
		check(t, owner, app)
	})
}

func TestScopedOpSupersede(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		op := kit.NewScopedOp(cx)
		var oldErr error
		op.Start(0, func(ctx context.Context) error {
			<-ctx.Done()
			oldErr = ctx.Err()
			return oldErr
		}, func(error) { t.Error("superseded callback ran") })
		synctest.Wait()
		if !op.Active() {
			t.Fatal("first attempt inactive")
		}

		release := make(chan struct{})
		var got string
		kit.StartScopedOp(op, 0, func(ctx context.Context) (string, error) {
			<-release
			return "new", ctx.Err()
		}, func(val string, err error) {
			if err != nil || op.Active() {
				t.Errorf("inside callback: err=%v active=%v", err, op.Active())
			}
			got = val
		})
		synctest.Wait()
		app.Settle()
		if !errors.Is(oldErr, context.Canceled) || !op.Active() {
			t.Errorf("after stale result: oldErr=%v active=%v", oldErr, op.Active())
		}
		close(release)
		synctest.Wait()
		app.Settle()
		if got != "new" || op.Active() {
			t.Fatalf("got=%q active=%v", got, op.Active())
		}
	})
}

func TestScopedOpCancel(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		op := kit.NewScopedOp(cx)
		unexpected := func(error) { t.Error("cancelled callback ran") }
		var cancelled bool
		op.Start(0, func(ctx context.Context) error {
			<-ctx.Done()
			cancelled = errors.Is(ctx.Err(), context.Canceled)
			return ctx.Err()
		}, unexpected)
		synctest.Wait()
		op.Cancel()
		op.Cancel()
		synctest.Wait()
		if !cancelled || op.Active() {
			t.Fatalf("cancelled=%v active=%v", cancelled, op.Active())
		}

		op.Start(0, func(context.Context) error { return nil }, unexpected)
		synctest.Wait()
		op.Cancel()
		app.Settle()
		if op.Active() {
			t.Fatal("cancelled queued result still active")
		}
	})
}

func TestScopedOpOwnerDisposed(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		caller := cx.Child()
		var op *kit.ScopedOp
		var cancelled bool
		caller.Run(func() {
			op = kit.NewScopedOp(cx)
			op.Start(0, func(ctx context.Context) error {
				<-ctx.Done()
				cancelled = errors.Is(ctx.Err(), context.Canceled)
				return ctx.Err()
			}, func(error) { t.Error("disposed callback ran") })
		})
		caller.Dispose()
		synctest.Wait()
		if cancelled || !op.Active() {
			t.Fatal("transient caller cancelled the owner's attempt")
		}
		cx.Dispose()
		synctest.Wait()
		app.Settle()
		if !cancelled || op.Active() {
			t.Fatalf("after disposal: cancelled=%v active=%v", cancelled, op.Active())
		}
	})
}

func TestScopedOpInvalidInputs(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		work := func(context.Context) error { t.Error("unexpected work"); return nil }
		op := kit.NewScopedOp(cx)
		op.Start(0, nil, nil)
		if op.Active() || kit.RunScopedOp(cx, kit.ScopedOpOptions{}) || kit.RunScopedOpResult(cx, kit.ScopedOpResultOptions[int]{}) {
			t.Fatal("started without work")
		}
		cx.Dispose()
		for _, invalid := range []*kit.ScopedOp{nil, kit.NewScopedOp(nil), op, kit.NewScopedOp(cx)} {
			invalid.Start(0, work, nil)
			if invalid.Active() {
				t.Error("started without live owner")
			}
			invalid.Cancel()
		}
		opts := kit.ScopedOpOptions{Work: work}
		if kit.RunScopedOp(nil, opts) || kit.RunScopedOp(cx, opts) {
			t.Error("one-shot started without live owner")
		}
		synctest.Wait()
		app.Settle()
	})
}

func TestRunScopedOpBusyAndGuard(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		busy := core.NewSignal(cx, false)
		var calls string
		allow := false
		opts := kit.ScopedOpOptions{
			Busy: busy,
			Work: func(context.Context) error { return nil },
			Finally: func() {
				if busy.GetUntracked() {
					t.Error("busy in Finally")
				}
				calls += "finally "
			},
			Guard:  func() bool { calls += "guard "; return allow },
			OnDone: func(error) { calls += "done" },
		}
		if !kit.RunScopedOp(cx, opts) || !busy.GetUntracked() || kit.RunScopedOp(cx, opts) {
			t.Fatal("expected exactly one start while busy")
		}
		synctest.Wait()
		if !busy.GetUntracked() || calls != "" {
			t.Fatal("UI state changed before delivery")
		}
		app.Settle()
		if calls != "finally guard " || busy.GetUntracked() {
			t.Fatalf("guard rejected: calls=%q busy=%v", calls, busy.GetUntracked())
		}
		allow = true
		calls = ""
		if !kit.RunScopedOp(cx, opts) {
			t.Fatal("could not restart after guard rejected")
		}
		synctest.Wait()
		app.Settle()
		if calls != "finally guard done" || busy.GetUntracked() {
			t.Fatalf("guard accepted: calls=%q busy=%v", calls, busy.GetUntracked())
		}
	})
}

func TestRunScopedOpFinallyDisposesOwner(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		kit.RunScopedOp(cx, kit.ScopedOpOptions{
			Work:    func(context.Context) error { return nil },
			Finally: cx.Dispose,
			OnDone:  func(error) { t.Error("OnDone after Finally disposed the owner") },
		})
		synctest.Wait()
		app.Settle()
		if !cx.Disposed() {
			t.Error("Finally did not run")
		}
	})
}

func TestRunScopedOpDispose(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		for _, cancel := range []bool{false, true} {
			owner := cx.Child()
			caller := owner.Child()
			release := make(chan struct{})
			var workCtx context.Context
			caller.Run(func() {
				kit.RunScopedOp(owner, kit.ScopedOpOptions{
					CancelOnDispose: cancel,
					Work: func(ctx context.Context) error {
						workCtx = ctx
						<-release
						return ctx.Err()
					},
					Finally: func() { t.Error("Finally after disposal") },
					Guard:   func() bool { t.Error("Guard after disposal"); return true },
					OnDone:  func(error) { t.Error("OnDone after disposal") },
				})
			})
			caller.Dispose()
			synctest.Wait()
			if workCtx == nil || workCtx.Err() != nil {
				t.Error("work did not survive caller disposal")
			}
			owner.Dispose()
			synctest.Wait()
			if workCtx != nil && errors.Is(workCtx.Err(), context.Canceled) != cancel {
				t.Errorf("CancelOnDispose=%v: err=%v", cancel, workCtx.Err())
			}
			close(release)
			synctest.Wait()
			app.Settle()
		}
	})
}

func TestRunScopedOpTimeout(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		var got error
		kit.RunScopedOp(cx, kit.ScopedOpOptions{
			Timeout: time.Second,
			Work: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
			OnDone: func(err error) { got = err },
		})
		time.Sleep(time.Second)
		synctest.Wait()
		app.Settle()
		if !errors.Is(got, context.DeadlineExceeded) {
			t.Fatalf("got %v, want deadline exceeded", got)
		}
	})
}

func TestRunScopedOpRootAndMatrix(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		a := &App{}
		var calls string
		hook := kit.ScopedOpOptions{
			Work:   func(context.Context) error { return nil },
			Guard:  a.sameMatrix(nil),
			OnDone: func(error) { calls += "hook" },
		}
		if a.runRootOp(hook) {
			t.Fatal("started without root")
		}
		a.rootCx = cx
		if !a.runRootOp(hook) {
			t.Fatal("hook needs no service")
		}
		synctest.Wait()
		app.Settle()
		if calls != "hook" {
			t.Fatal("nil-service hook dropped")
		}

		svc := new(matrix.Service).Backend()
		opts := matrixOp{
			Work: func(_ context.Context, captured backend.Service) error {
				if captured != svc {
					t.Error("wrong service captured")
				}
				return nil
			},
			Finally: func() { calls += " finally" },
			OnOK:    func() { calls += " ok" },
			OnDone:  func(error) { calls += " done" },
		}
		if a.runMatrixOp(cx, opts) {
			t.Fatal("started without service")
		}
		a.matrix = svc
		if a.runMatrixOp(cx, matrixOp{}) || !a.runMatrixOp(cx, opts) {
			t.Fatal("expected only the valid operation to start")
		}
		a.matrix = new(matrix.Service).Backend()
		synctest.Wait()
		app.Settle()
		if calls != "hook finally" {
			t.Fatalf("after account switch: %q", calls)
		}
		a.matrix = svc
		a.runMatrixOp(cx, opts)
		synctest.Wait()
		app.Settle()
		if calls != "hook finally finally ok done" {
			t.Fatalf("same account: %q", calls)
		}
	})
}

func TestRunScopedOpMatrixResultError(t *testing.T) {
	t.Parallel()
	testScopedOp(t, func(t *testing.T, cx *core.Scope, app *nsgotest.App) {
		a := &App{ChatPane: ChatPane{WindowController: &WindowController{}, matrix: new(matrix.Service).Backend()}, rootCx: cx}
		a.toastText = core.NewSignal(cx, "")
		a.toastLimit = core.NewSignal(cx, mxmodel.UserLimit{})
		failure := errors.New("operation failed")
		var calls string
		runMatrixOpResult(a, cx, matrixOpResult[int]{
			Work: func(context.Context, backend.Service) (int, error) { return 42, failure },
			ErrToast: func(owner *core.Scope, reason string) string {
				if owner != cx || reason == "" {
					t.Error("missing scope or formatted reason")
				}
				calls += "toast"
				return "failed"
			},
			OnOK: func(int) { t.Error("OnOK on failure") },
			OnDone: func(val int, err error) {
				if val != 42 || !errors.Is(err, failure) {
					t.Errorf("got (%d, %v)", val, err)
				}
				calls += " done"
			},
		})
		synctest.Wait()
		app.Settle()
		if calls != "toast done" || a.toastText.GetUntracked() != "failed" {
			t.Fatalf("calls=%q toast=%q", calls, a.toastText.GetUntracked())
		}
	})
}
