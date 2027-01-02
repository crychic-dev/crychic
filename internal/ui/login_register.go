// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"crychic/internal/matrix/uia"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/config"
	"crychic/internal/locales"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const defaultRegisterAvailDebounce = 350 * time.Millisecond

// loginAuthService is what the login and registration wizard needs from the backend.
type loginAuthService interface {
	DiscoverAndGetFlows(ctx context.Context, raw string) (*mxmodel.LoginInfo, error)
	Login(ctx context.Context, homeserver, username, password string) error
	LoginBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error
	LoginDeviceCode(ctx context.Context, info *mxmodel.LoginInfo, onCode func(mxmodel.DeviceCode)) error
	LoginWithToken(ctx context.Context, info *mxmodel.LoginInfo, token string) error
	RegisterBrowser(ctx context.Context, info *mxmodel.LoginInfo, copyFn func(acceptLang string) mxmodel.AuthCallbackCopy, browser mxmodel.AuthBrowser) error
	CheckUsernameAvailable(ctx context.Context, homeserverURL, username string) error
	Register(ctx context.Context, req mxmodel.RegisterRequest) error
	RegisterGuest(ctx context.Context, homeserverURL string) error
	Verify(ctx context.Context, recoveryKey string) error
}

func (a *App) loginAuthService() loginAuthService {
	if a.loginAuthOverride != nil {
		return a.loginAuthOverride
	}
	if svc := a.authService(); svc != nil {
		return svc
	}
	return nil
}

func (a *App) usernameCheckDebounce() time.Duration {
	if a.registerAvailDebounce > 0 {
		return a.registerAvailDebounce
	}
	return defaultRegisterAvailDebounce
}

type usernameAvailStatus uint8

const (
	usernameAvailIdle usernameAvailStatus = iota
	usernameAvailChecking
	usernameAvailOK
	usernameAvailBad
)

type registerController struct {
	cx           *core.Scope
	app          *App
	loginInfo    *core.Signal[*mxmodel.LoginInfo]
	registerMode *core.Signal[bool]
	busy         *core.Signal[bool]
	errMsg       *core.Signal[string]

	username        *core.Signal[string]
	password        *core.Signal[string]
	confirmPassword *core.Signal[string]
	token           *core.Signal[string]
	uia             *core.Signal[*mxmodel.RegisterUIARequiredError]

	availStatus *core.Signal[usernameAvailStatus]
	availErr    *core.Signal[string]
	availShown  bool

	attempt   int
	regCancel context.CancelFunc

	// availCheck owns the running username check: its debounce, request and
	// answer all end with it.
	availCheck *core.Scope
}

// usernameQuery is a username to check on a homeserver, zero while there is
// nothing to check.
type usernameQuery struct{ homeserverURL, user string }

func newRegisterController(
	cx *core.Scope,
	app *App,
	loginInfo *core.Signal[*mxmodel.LoginInfo],
	registerMode *core.Signal[bool],
	busy *core.Signal[bool],
	errMsg *core.Signal[string],
) *registerController {
	rc := &registerController{
		cx:              cx,
		app:             app,
		loginInfo:       loginInfo,
		registerMode:    registerMode,
		busy:            busy,
		errMsg:          errMsg,
		username:        core.NewSignal(cx, ""),
		password:        core.NewSignal(cx, ""),
		confirmPassword: core.NewSignal(cx, ""),
		token:           core.NewSignal(cx, ""),
		uia:             core.NewSignal[*mxmodel.RegisterUIARequiredError](cx, nil),
		availStatus:     core.NewSignal(cx, usernameAvailIdle),
		availErr:        core.NewSignal(cx, ""),
	}
	cx.Cleanup(rc.cancelRegister)
	core.Watch(cx, rc.usernameQuery, rc.scheduleAvailCheck)
	return rc
}

// usernameQuery returns the username to check while editing in traditional
// registration mode.
func (rc *registerController) usernameQuery() usernameQuery {
	info := rc.loginInfo.Get()
	user := strings.TrimSpace(rc.username.Get())
	if !rc.registerMode.Get() || info == nil || !info.SupportsRegister || rc.uia.Get() != nil || user == "" {
		return usernameQuery{}
	}
	return usernameQuery{homeserverURL: info.HomeserverURL, user: user}
}

func (rc *registerController) cancelAvailCheck() {
	if rc.availCheck != nil {
		rc.availCheck.Dispose()
		rc.availCheck = nil
	}
}

func (rc *registerController) clearAvailErrorIfShown() {
	if rc.availShown && rc.errMsg.GetUntracked() == rc.availErr.GetUntracked() {
		rc.errMsg.Set("")
	}
	rc.availShown = false
}

// scheduleAvailCheck checks q's username once typing pauses.
func (rc *registerController) scheduleAvailCheck(q usernameQuery) {
	rc.cancelAvailCheck()
	rc.clearAvailErrorIfShown()
	rc.availStatus.Set(usernameAvailIdle)
	rc.availErr.Set("")
	svc := rc.app.loginAuthService()
	if q == (usernameQuery{}) || svc == nil {
		return
	}
	check := rc.cx.Child()
	rc.availCheck = check
	kit.NewScopeTimer(check).After(rc.app.usernameCheckDebounce(), func() {
		rc.availStatus.Set(usernameAvailChecking)
		ctx, cancel := context.WithTimeout(check.Context(), 10*time.Second)
		go func() {
			defer cancel()
			err := svc.CheckUsernameAvailable(ctx, q.homeserverURL, q.user)
			check.Post(func() { rc.finishAvailCheck(err) })
		}()
	})
}

func (rc *registerController) finishAvailCheck(err error) {
	switch {
	case err == nil:
		rc.clearAvailErrorIfShown()
		rc.availStatus.Set(usernameAvailOK)
		rc.availErr.Set("")
	case errors.Is(err, mxmodel.ErrUsernameInUse), errors.Is(err, mxmodel.ErrUsernameInvalid), errors.Is(err, mxmodel.ErrUsernameExclusive):
		msg := rc.app.inlineMatrixError(locales.For(rc.cx), err)
		rc.availStatus.Set(usernameAvailBad)
		rc.availErr.Set(msg)
		rc.errMsg.Set(msg)
		rc.availShown = true
	default:
		// Transient errors or rate limits do not block submitting the form.
		rc.availStatus.Set(usernameAvailIdle)
		rc.availErr.Set("")
	}
}

func (rc *registerController) open(prefillUser string) {
	rc.reset()
	if prefillUser != "" {
		rc.username.Set(prefillUser)
	}
}

func (rc *registerController) cancelRegister() {
	if rc.regCancel != nil {
		rc.regCancel()
		rc.regCancel = nil
	}
}

func (rc *registerController) leaveStage() {
	rc.cancelRegister()
	rc.attempt++
	rc.busy.Set(false)
	rc.uia.Set(nil)
	rc.token.Set("")
	rc.errMsg.Set("")
}

func (rc *registerController) reset() {
	rc.cancelRegister()
	rc.attempt++
	rc.busy.Set(false)
	rc.cancelAvailCheck()
	rc.clearAvailErrorIfShown()
	rc.username.Set("")
	rc.password.Set("")
	rc.confirmPassword.Set("")
	rc.token.Set("")
	rc.uia.Set(nil)
	rc.availStatus.Set(usernameAvailIdle)
	rc.availErr.Set("")
}

func (rc *registerController) submit(isWaiting func() bool) {
	info := rc.loginInfo.Get()
	svc := rc.app.loginAuthService()
	if info == nil || !info.SupportsRegister || rc.busy.Get() || isWaiting() || svc == nil {
		return
	}

	user := strings.TrimSpace(rc.username.Get())
	pass := rc.password.Get()
	confirm := rc.confirmPassword.Get()
	stage := rc.uia.Get()

	var auth *mxmodel.RegisterUIAuth
	if stage == nil {
		if user == "" || pass == "" {
			rc.errMsg.Set(locales.RegisterErrEnterCredentials(rc.cx))
			return
		}
		if pass != confirm {
			rc.errMsg.Set(locales.AccountPasswordMismatch(rc.cx))
			return
		}
		if rc.availStatus.Get() == usernameAvailBad {
			if msg := rc.availErr.Get(); msg != "" {
				rc.errMsg.Set(msg)
				rc.availShown = true
				return
			}
		}
	} else {
		if stage.NextStage == mxmodel.AuthTypeRegistrationToken && strings.TrimSpace(rc.token.Get()) == "" {
			rc.errMsg.Set(locales.ErrRegisterTokenRequired(rc.cx))
			return
		}
		auth = stage.Answer(rc.token.Get())
	}

	rc.cancelAvailCheck()
	rc.cancelRegister()
	ctx, cancel := context.WithCancel(context.Background())
	rc.regCancel = cancel
	rc.attempt++
	attempt := rc.attempt
	rc.busy.Set(true)
	rc.availShown = false
	rc.errMsg.Set("")

	req := mxmodel.RegisterRequest{
		HomeserverURL: info.HomeserverURL,
		Username:      user,
		Password:      pass,
		Auth:          auth,
	}
	go func() {
		defer cancel()
		err := svc.Register(ctx, req)
		rc.cx.Post(func() {
			if attempt != rc.attempt {
				return
			}
			rc.regCancel = nil
			rc.busy.Set(false)

			var need *mxmodel.RegisterUIARequiredError
			if errors.As(err, &need) && need != nil {
				rc.uia.Set(need)
				if need.NextStage != mxmodel.AuthTypeRegistrationToken {
					rc.token.Set("")
				}
				if need.Rejected {
					if need.ErrorMsg != "" {
						rc.errMsg.Set(need.ErrorMsg)
					} else {
						rc.errMsg.Set(locales.RegisterStageRejected(rc.cx))
					}
				} else {
					rc.errMsg.Set("")
				}
				return
			}
			if err != nil {
				var weak *uia.WeakPasswordError
				if errors.Is(err, mxmodel.ErrUsernameInUse) ||
					errors.Is(err, mxmodel.ErrUsernameInvalid) ||
					errors.Is(err, mxmodel.ErrUsernameExclusive) ||
					errors.As(err, &weak) {
					rc.uia.Set(nil)
					rc.token.Set("")
				}
				rc.errMsg.Set(rc.app.inlineMatrixError(locales.For(rc.cx), err))
				return
			}

			rc.reset()
			if rc.app.prefsStore != nil {
				rc.app.prefsStore.Update(func(p *config.Preferences) {
					p.LastHomeserver = info.HomeserverURL
				})
			}
			rc.app.showToast(locales.RegisterAccountCreated(rc.cx))
		})
	}()
}

func (a *App) registerStepView(
	cx *core.Scope,
	info *mxmodel.LoginInfo,
	rc *registerController,
	waitingBrowser *core.Signal[bool],
	isWaiting func() bool,
	stopLoginWait func(),
	doBrowserRegister func(),
	onBackToLogin func(),
) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if stage := rc.uia.Get(); stage != nil {
			return a.registerUIAView(cx, info, rc, stage, isWaiting)
		}

		submit := func() { rc.submit(isWaiting) }

		var children []core.Node
		children = append(children, core.View{
			Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)},
			Children: []core.Node{
				core.Text{
					ContentFunc: func() string { return locales.RegisterCreateAccountOn(cx, info.ServerName) },
					Style: core.Style{
						FontSize:   kit.Pt(cx, 24),
						FontWeight: core.FontWeightBold,
						Color:      theme.ColorText,
						TextAlign:  core.TextAlignCenter,
					},
				},
				core.Text{
					Content: info.HomeserverURL,
					Style: core.Style{
						FontSize: kit.Pt(cx, 12.5),
						Color:    theme.ColorTextMuted,
					},
				},
			},
		})

		if info.SupportsOAuthRegister {
			methods := []core.Node{
				kit.WithTestID(
					a.loginMethodButton(
						func() string { return locales.RegisterContinueInBrowser(cx) },
						func() string { return locales.LoginWaitingForBrowser(cx) },
						waitingBrowser.Get,
						kit.ButtonSuggested,
						doBrowserRegister,
					),
					"register-browser-button",
				),
				// Fixed-height slot for Cancel so the button never shifts layout.
				core.View{
					Style: core.Style{
						Height:         core.Pt(kit.Pt(cx, 34)),
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
					},
					Children: []core.Node{
						core.Show{
							When: isWaiting,
							Then: func(cx *core.Scope) core.Node {
								return kit.CompactButton(cx, func() string { return locales.CommonCancel(cx) }, kit.ButtonFlat, stopLoginWait)
							},
						},
					},
				},
			}
			children = append(children, core.View{
				Style:    core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
				Children: methods,
			})
		}

		if info.SupportsOAuthRegister && info.SupportsRegister {
			children = append(children, core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        kit.Pt(cx, 12),
				},
				Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(1), Background: theme.ColorHairline}},
					core.Text{
						ContentFunc: func() string { return locales.CommonOr(cx) },
						Style:       core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSubtle},
					},
					core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(1), Background: theme.ColorHairline}},
				},
			})
		}

		if info.SupportsRegister {
			btnKind := kit.ButtonSuggested
			if info.SupportsOAuthRegister {
				btnKind = kit.ButtonRegular
			}
			children = append(children,
				kit.BoxedList(cx,
					kit.WithTestID(
						kit.EntryRowWithSuffix(
							cx,
							func() string { return locales.LoginUsername(cx) },
							func() string { return "alice" },
							rc.username,
							false,
							submit,
							a.registerUsernameSuffix(cx, rc),
						),
						"register-username",
					),
					kit.WithTestID(
						kit.EntryRow(cx, func() string { return locales.LoginPassword(cx) }, nil, rc.password, true, submit),
						"register-password",
					),
					kit.WithTestID(
						kit.EntryRow(cx, func() string { return locales.AccountConfirmPassword(cx) }, nil, rc.confirmPassword, true, submit),
						"register-confirm-password",
					),
				),
				core.View{
					Style: core.Style{AlignItems: core.AlignCenter},
					Children: []core.Node{
						kit.WithTestID(
							kit.PillButtonBusy(cx, func() string { return locales.LoginCreateAccount(cx) }, btnKind, rc.busy.Get, submit),
							"register-submit",
						),
					},
				},
			)
		}

		children = append(children, core.View{
			Style: core.Style{AlignItems: core.AlignCenter},
			Children: []core.Node{
				kit.WithTestID(
					kit.CompactButton(cx, func() string { return locales.LoginLogInInstead(cx) }, kit.ButtonFlat, onBackToLogin),
					"register-back-to-login",
				),
			},
		})

		return core.View{
			Style:    core.Style{Gap: kit.Pt(cx, 18)},
			Children: children,
		}
	})
}

func (a *App) registerUsernameSuffix(cx *core.Scope, rc *registerController) core.Node {
	// Fixed 24x24 container keeps the entry width stable across status transitions.
	return core.View{
		Style: core.Style{
			Width:          core.Pt(kit.Pt(cx, 24)),
			Height:         core.Pt(kit.Pt(cx, 24)),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				switch rc.availStatus.Get() {
				case usernameAvailChecking:
					return core.View{
						Tooltip: kit.Tooltip(func() string { return locales.RegisterCheckingUsername(cx) }),
						Children: []core.Node{
							nsui.Spinner{
								Size:      kit.Pt(cx, 16),
								LineWidth: kit.Pt(cx, 2),
								Tint:      func() core.Color { return a.roles().Accent },
							},
						},
					}
				case usernameAvailOK:
					return core.View{
						TestID:  "register-username-available",
						Tooltip: kit.Tooltip(func() string { return locales.RegisterUsernameAvailable(cx) }),
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.Check(),
								Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorSuccess},
							},
						},
					}
				case usernameAvailBad:
					return core.View{
						TestID:  "register-username-unavailable",
						Tooltip: kit.Tooltip(rc.availErr.Get),
						Children: []core.Node{
							core.Icon{
								SVG:   lucide.CircleAlert(),
								Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorDanger},
							},
						},
					}
				default:
					return core.View{}
				}
			}),
		},
	}
}

func (a *App) registerUIAView(
	cx *core.Scope,
	info *mxmodel.LoginInfo,
	rc *registerController,
	stage *mxmodel.RegisterUIARequiredError,
	isWaiting func() bool,
) core.Node {
	submit := func() { rc.submit(isWaiting) }

	var titleFn, descFn, actionFn func() string
	var body core.Node
	switch stage.NextStage {
	case mxmodel.AuthTypeRegistrationToken:
		titleFn = func() string { return locales.RegisterTokenTitle(cx) }
		descFn = func() string { return locales.RegisterTokenDesc(cx, info.ServerName) }
		actionFn = func() string { return locales.CommonContinue(cx) }
		body = kit.BoxedList(cx,
			kit.WithTestID(
				kit.EntryRow(cx, func() string { return locales.RegisterTokenLabel(cx) }, nil, rc.token, false, submit),
				"register-token-entry",
			),
		)
	case mxmodel.AuthTypeTerms:
		titleFn = func() string { return locales.RegisterTermsTitle(cx) }
		descFn = func() string { return locales.RegisterTermsDesc(cx, info.ServerName) }
		actionFn = func() string { return locales.RegisterTermsAgree(cx) }
		if len(stage.Policies) > 0 {
			rows := make([]core.Node, 0, len(stage.Policies))
			for _, pol := range stage.Policies {
				policy := pol
				rows = append(rows, kit.ActionRow(
					cx,
					func() string {
						doc := policy.DocFor(i18n.Language(cx))
						if doc.Name != "" {
							return doc.Name
						}
						return policy.ID
					},
					func() string { return policy.DocFor(i18n.Language(cx)).URL },
					kit.ExternalLinkIcon(cx),
					func() {
						if u := policy.DocFor(i18n.Language(cx)).URL; u != "" {
							cx.OpenURL(u, nil)
						}
					},
				))
			}
			body = kit.BoxedList(cx, rows...)
		}
	default:
		titleFn = func() string { return locales.RegisterBrowserStageTitle(cx) }
		descFn = func() string { return locales.RegisterBrowserStageDesc(cx, info.ServerName) }
		actionFn = func() string { return locales.CommonContinue(cx) }
		fallbackURL := stage.FallbackURL
		body = kit.BoxedList(cx,
			kit.WithTestID(
				kit.ActionRow(
					cx,
					func() string { return locales.RegisterOpenVerification(cx) },
					func() string { return locales.RegisterOpenVerificationDesc(cx) },
					kit.ExternalLinkIcon(cx),
					func() {
						if fallbackURL != "" {
							cx.OpenURL(fallbackURL, nil)
						}
					},
				),
				"register-open-fallback",
			),
		)
	}

	headerChildren := []core.Node{
		core.Text{
			ContentFunc: titleFn,
			Style: core.Style{
				FontSize:   kit.Pt(cx, 24),
				FontWeight: core.FontWeightBold,
				Color:      theme.ColorText,
				TextAlign:  core.TextAlignCenter,
			},
		},
		core.Text{
			ContentFunc: descFn,
			Style: core.Style{
				FontSize:   kit.Pt(cx, 13.5),
				LineHeight: kit.Pt(cx, 20),
				Color:      theme.ColorTextMuted,
				TextAlign:  core.TextAlignCenter,
			},
		},
	}
	if stage.StageCount > 1 && stage.StageIndex > 0 {
		step, total := strconv.Itoa(stage.StageIndex), strconv.Itoa(stage.StageCount)
		headerChildren = append(headerChildren, core.Text{
			ContentFunc: func() string { return locales.RegisterStepProgress(cx, step, total) },
			Style: core.Style{
				FontSize: kit.Pt(cx, 12),
				Color:    theme.ColorTextSubtle,
			},
		})
	}

	children := []core.Node{
		core.View{
			Style:    core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
			Children: headerChildren,
		},
	}
	if body != nil {
		children = append(children, body)
	}
	children = append(children, core.View{
		Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
		Children: []core.Node{
			kit.WithTestID(
				kit.PillButtonBusy(cx, actionFn, kit.ButtonSuggested, rc.busy.Get, submit),
				"register-uia-submit",
			),
			kit.WithTestID(
				kit.CompactButton(cx, func() string { return locales.CommonBack(cx) }, kit.ButtonFlat, rc.leaveStage),
				"register-uia-back",
			),
		},
	})

	return core.View{
		Style:    core.Style{Gap: kit.Pt(cx, 18)},
		Children: children,
	}
}
