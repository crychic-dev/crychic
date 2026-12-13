// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"pingwink/assets"
	"pingwink/internal/locales"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

type Methods struct {
	Server, User string
	Password     func(context.Context, string, string) error
	Browser      func(context.Context, func(string)) error
}

func Login(cx *core.Scope, discover func(context.Context, string) (Methods, error)) core.Node {
	address := core.NewSignal(cx, "")
	server := core.NewSignal[*Methods](cx, nil)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		f := newForm(cx)
		methods := server.Get()
		if methods == nil {
			next := func() {
				raw := strings.TrimSpace(address.Get())
				if raw == "" {
					f.problem.Set(locales.LoginErrEnterHomeserver(cx))
					return
				}
				f.run(func(ctx context.Context) error {
					m, err := discover(ctx, raw)
					if err == nil {
						cx.Post(func() { server.Set(&m) })
					}
					return err
				})
			}
			return f.page(locales.LoginChooseHomeserver(cx),
				f.field("server", locales.LoginCustomHomeserver(cx), address, false, next),
				f.action("discover", locales.CommonContinue(cx), next))
		}
		var fields []core.Node
		if methods.Browser != nil {
			fields = append(fields, f.action("browser", locales.LoginContinueInBrowser(cx), func() {
				f.run(func(ctx context.Context) error {
					return methods.Browser(ctx, func(url string) {
						cx.Post(func() {
							if ctx.Err() == nil {
								cx.OpenURL(url, nil)
							}
						})
					})
				})
			}))
		}
		if methods.Password != nil {
			user, secret := core.NewSignal(cx, methods.User), core.NewSignal(cx, "")
			submit := func() {
				u, p := strings.TrimSpace(user.Get()), secret.Get()
				if u == "" || p == "" {
					f.problem.Set(locales.LoginErrEnterCredentials(cx))
					return
				}
				f.run(func(ctx context.Context) error { return methods.Password(ctx, u, p) })
			}
			fields = append(fields, f.field("user", locales.LoginUsername(cx), user, false, nil),
				f.field("password", locales.LoginPassword(cx), secret, true, submit),
				f.action("login", locales.LoginLogIn(cx), submit))
		}
		if len(fields) == 0 {
			f.problem.Set(locales.ErrAuthNoLoginMethod(cx, methods.Server))
		}
		fields = append(fields, gtk.Action(cx, "back", func() string { return locales.CommonBack(cx) }, func() { server.Set(nil) }))
		return f.page(locales.LoginLogInTo(cx, methods.Server), fields...)
	})
}

func Recovery(cx *core.Scope, verify func(context.Context, string) error) core.Node {
	f := newForm(cx)
	key := core.NewSignal(cx, "")
	submit := func() {
		value := strings.TrimSpace(key.Get())
		if value == "" {
			f.problem.Set(locales.LoginErrEnterRecoveryKey(cx))
			return
		}
		f.run(func(ctx context.Context) error { return verify(ctx, value) })
	}
	return f.page(locales.VerifyEnterRecoveryTitle(cx), f.field("recovery", locales.VerifyRecoveryKeyLabel(cx), key, true, submit), f.action("verify", locales.VerifyAction(cx), submit))
}

type form struct {
	cx      *core.Scope
	ctx     context.Context
	busy    *core.Signal[bool]
	problem *core.Signal[string]
}

func newForm(cx *core.Scope) *form {
	return &form{cx: cx, ctx: cx.Context(), busy: core.NewSignal(cx, false), problem: core.NewSignal(cx, "")}
}

func (f *form) run(work func(context.Context) error) {
	if f.ctx.Err() != nil || f.busy.Get() {
		return
	}
	f.busy.Set(true)
	f.problem.Set("")
	go func() {
		err := work(f.ctx)
		f.cx.Post(func() {
			f.busy.Set(false)
			if err != nil {
				f.problem.Set(locales.AuthCallbackFailedTitle(f.cx))
			}
		})
	}()
}

func (f *form) field(key, label string, v *core.Signal[string], secret bool, submit func()) core.Node {
	input := core.Input{TestID: key, Label: label, Value: v.Get, OnChange: v.Set, Masked: secret, NoAutoCorrect: true, Disabled: f.busy.Get,
		OnSubmit: func(string) {
			if submit != nil {
				submit()
			}
		}}
	if key == "password" {
		input.AutoComplete = core.AutoCompletePassword
	}
	return gtk.Field(f.cx, input)
}

func (f *form) action(key, label string, fn func()) core.Node {
	b := gtk.Action(f.cx, key, func() string {
		if f.busy.Get() {
			return locales.ModalLoading(f.cx)
		}
		return label
	}, fn)
	b.Disabled = f.busy.Get
	b.Busy = f.busy.Get
	return b
}

func (f *form) page(title string, fields ...core.Node) core.Node {
	body := []core.Node{core.Image{TestID: "app-logo", Source: core.ImageSource{Data: assets.AppLogo}, Label: locales.AppName(f.cx), Style: core.Style{Width: core.Pt(64), Height: core.Pt(64)}}, core.Text{Content: title, StyleFunc: func() core.Style {
		s := typography.Title.Style()
		s.Color = gtk.Colors(f.cx).Text
		return s
	}}}
	body = append(body, fields...)
	body = append(body, core.Text{ContentFunc: f.problem.Get, StyleFunc: func() core.Style {
		return core.Style{FontSize: typography.Body.Size(), MinHeight: core.Pt(42), Color: gtk.Colors(f.cx).Text}
	}})
	return gtk.Center(core.View{Style: core.Style{Width: core.Pct(94), MaxWidth: core.Pt(400), Padding: core.All(18), Gap: 12}, Children: body})
}
