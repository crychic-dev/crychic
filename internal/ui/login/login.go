// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package login

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

type presetHomeserver struct {
	Domain      string
	Description func(*core.Scope) string
}

var commonHomeservers = []presetHomeserver{
	{Domain: "matrix.org", Description: locales.LoginPresetMatrixOrg},
	{Domain: "mozilla.org", Description: locales.LoginPresetMozilla},
	{Domain: "catgirl.cloud", Description: locales.LoginPresetCatgirlCloud},
	{Domain: "unredacted.org", Description: locales.LoginPresetUnredactedOrg},
}

var loginEasterEggs = map[string]func(*core.Scope) string{
	"wechat.com":          locales.LoginEasterEggWeChat,
	"qq.com":              locales.LoginEasterEggQQ,
	"t.me":                locales.LoginEasterEggTelegram,
	"discord.com":         locales.LoginEasterEggDiscord,
	"signal.org":          locales.LoginEasterEggSignal,
	"whatsapp.com":        locales.LoginEasterEggWhatsApp,
	"slack.com":           locales.LoginEasterEggSlack,
	"teams.microsoft.com": locales.LoginEasterEggTeams,
}

type homeserverEntry struct {
	*core.Signal[string]
	seen map[string]bool
	egg  *core.Signal[func(*core.Scope) string]
}

func (entry *homeserverEntry) Set(raw string) {
	previous := entry.GetUntracked()
	entry.Signal.Set(raw)
	domain := strings.ToLower(strings.TrimSpace(raw))
	title := loginEasterEggs[domain]
	if title == nil && entry.egg.GetUntracked() == nil {
		return
	}
	if strings.EqualFold(domain, strings.TrimSpace(previous)) {
		return
	}
	if title != nil && !entry.seen[domain] {
		entry.seen[domain] = true
		switch len(entry.seen) {
		case 3:
			title = locales.LoginEasterEggHaruhikage
		case 5:
			title = locales.LoginEasterEggLifetime
		}
	}
	entry.egg.Set(title)
}

func (entry *homeserverEntry) hasEasterEgg() bool { return entry.egg.Get() != nil }

func (entry *homeserverEntry) heading(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{Width: core.Pct(100), Height: core.Pt(kit.Pt(cx, 32)), JustifyContent: core.JustifyCenter},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					if title := entry.egg.Get(); title != nil {
						return title(cx)
					}
					return locales.LoginChooseHomeserver(cx)
				},
				MaxLines:             1,
				AdjustsFontSizeToFit: true,
				MinimumFontScale:     0.6,
				Style: core.Style{
					FontSize:   kit.Pt(cx, 24),
					FontWeight: core.FontWeightBold,
					Color:      theme.ColorText,
					TextAlign:  core.TextAlignCenter,
				},
			},
		},
	}
}

func (host Host) httpLoginWarning(cx *core.Scope, target string, cancel, connect func()) core.Node {
	return core.View{
		Style: core.Style{Gap: kit.Pt(cx, 12)},
		Children: []core.Node{
			kit.StatusPage(cx, lucide.LockOpen, func() string { return locales.LoginHTTPTitle(cx) }, func() string {
				return target + "\n\n" + locales.LoginHTTPWarning(cx)
			}),
			kit.PillButton(cx, func() string { return locales.CommonCancel(cx) }, kit.ButtonRegular, cancel),
			kit.PillButton(cx, func() string { return locales.LoginHTTPConnect(cx) }, kit.ButtonDestructive, connect),
		},
	}
}

// View is the whole page.
func View(cx *core.Scope, host Host) core.Node {
	customServer := &homeserverEntry{
		Signal: core.NewSignal(cx, ""),
		seen:   make(map[string]bool),
		egg:    core.NewSignalFunc[func(*core.Scope) string](cx, nil, nil),
	}
	loginInfo := core.NewSignal[*mxmodel.LoginInfo](cx, nil)

	username := core.NewSignal(cx, "")
	password := core.NewSignal(cx, "")
	recoveryKey := core.NewSignal(cx, "")
	verifyBy := core.NewSignal(cx, VerifyChoose)
	resetBusy := core.NewSignal(cx, false)
	verification := host.Verification(cx)

	checkingTarget := core.NewSignal(cx, "")
	busy := core.NewSignal(cx, false)
	waitingBrowser := core.NewSignal(cx, false)
	waitingDevice := core.NewSignal(cx, false)
	deviceCode := core.NewSignal[*mxmodel.DeviceCode](cx, nil)
	registerMode := core.NewSignal(cx, false)
	tokenMode := core.NewSignal(cx, false)
	loginCode := core.NewSignal(cx, "")
	errMsg := core.NewSignal(cx, "")
	reg := newRegisterController(cx, host, loginInfo, registerMode, busy, errMsg)

	// An added account authenticates through its own pending session.
	loginService := func() (AuthService, func() bool) {
		svc := host.authService()
		return svc, func() bool { return host.Service() == svc }
	}

	pendingHTTP := core.NewSignal(cx, "")
	discover := func(slotKey, target string) {
		svc, current := loginService()
		if busy.Get() || svc == nil {
			return
		}
		if target == "" {
			errMsg.Set(locales.LoginErrEnterHomeserver(cx))
			return
		}
		checkingTarget.Set(slotKey)
		errMsg.Set("")
		kit.RunScopedOpResult(cx, kit.ScopedOpResultOptions[*mxmodel.LoginInfo]{
			Busy:            busy,
			Timeout:         15 * time.Second,
			CancelOnDispose: true,
			Guard:           current,
			Finally:         func() { checkingTarget.Set("") },
			Work: func(ctx context.Context) (*mxmodel.LoginInfo, error) {
				return svc.DiscoverAndGetFlows(ctx, target)
			},
			OnDone: func(info *mxmodel.LoginInfo, err error) {
				if err != nil {
					errMsg.Set(host.ErrorText(cx, err))
					return
				}
				if info == nil {
					return
				}
				registerMode.Set(false)
				tokenMode.Set(false)
				loginCode.Set("")
				reg.reset()
				loginInfo.Set(info)
				if info.PrefillUser != "" {
					username.Set(info.PrefillUser)
				}
				password.Set("")
				errMsg.Set("")
			},
		})
	}

	checkServer := func(slotKey, target string) {
		target = strings.TrimSpace(target)
		if !busy.Get() && mxmodel.NeedsHTTPConfirmation(target) {
			errMsg.Set("")
			pendingHTTP.Set(target)
			return
		}
		discover(slotKey, target)
	}

	submitCustomServer := func() {
		if !customServer.hasEasterEgg() {
			checkServer("__custom__", customServer.Get())
		}
	}

	showError := func(err error) { errMsg.Set(host.ErrorText(cx, err)) }
	signedIn := func(info *mxmodel.LoginInfo, message string) {
		if info != nil && host.Prefs != nil {
			host.Prefs.Update(func(p *config.Preferences) {
				p.LastHomeserver = info.HomeserverURL
			})
		}
		host.Toast(message)
	}
	loginWait := kit.NewScopedOp(cx)
	isWaiting := func() bool { return waitingBrowser.Get() || waitingDevice.Get() }
	stopLoginWait := func() {
		loginWait.Cancel()
		waitingBrowser.Set(false)
		waitingDevice.Set(false)
		deviceCode.Set(nil)
	}
	startLoginWait := func(
		waiting *core.Signal[bool], current func() bool, login func(context.Context) error,
		success func(*core.Scope) string, onError func(error),
	) {
		info := loginInfo.Get()
		waiting.Set(true)
		errMsg.Set("")
		loginWait.Start(0, login, func(err error) {
			stopLoginWait()
			if !current() || errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				onError(err)
				return
			}
			signedIn(info, success(cx))
		})
	}

	doBrowserLogin := func() {
		info := loginInfo.Get()
		svc, current := loginService()
		if info == nil || busy.Get() || isWaiting() || svc == nil {
			return
		}
		lang, browser := i18n.Language(cx), host.Browser(cx)
		startLoginWait(waitingBrowser, current, func(ctx context.Context) error {
			return svc.LoginBrowser(ctx, info, func(acceptLang string) mxmodel.AuthCallbackCopy {
				return CallbackCopy(lang, acceptLang)
			}, browser)
		}, locales.LoginSignedIn, showError)
	}

	doBrowserRegister := func() {
		info := loginInfo.Get()
		svc, current := loginService()
		if info == nil || !info.SupportsOAuthRegister || busy.Get() || isWaiting() || svc == nil {
			return
		}
		lang, browser := i18n.Language(cx), host.Browser(cx)
		startLoginWait(waitingBrowser, current, func(ctx context.Context) error {
			return svc.RegisterBrowser(ctx, info, func(acceptLang string) mxmodel.AuthCallbackCopy {
				return CallbackCopy(lang, acceptLang)
			}, browser)
		}, locales.RegisterAccountCreated, showError)
	}

	doDeviceLogin := func() {
		info := loginInfo.Get()
		svc, current := loginService()
		if info == nil || busy.Get() || isWaiting() || svc == nil {
			return
		}
		startLoginWait(waitingDevice, current, func(ctx context.Context) error {
			return svc.LoginDeviceCode(ctx, info, func(code mxmodel.DeviceCode) {
				cx.Post(func() {
					if ctx.Err() == nil && current() {
						deviceCode.Set(&code)
					}
				})
			})
		}, locales.LoginSignedIn, func(err error) {
			switch {
			case errors.Is(err, mxmodel.ErrDeviceCodeExpired):
				errMsg.Set(locales.LoginDeviceCodeExpired(cx))
			case errors.Is(err, mxmodel.ErrDeviceCodeDenied):
				errMsg.Set(locales.LoginDeviceCodeDenied(cx))
			default:
				showError(err)
			}
		})
	}

	runAuth := func(current func() bool, work func(context.Context) error, onSuccess func()) {
		errMsg.Set("")
		kit.RunScopedOp(cx, kit.ScopedOpOptions{
			Busy:  busy,
			Guard: current,
			Work:  work,
			OnDone: func(err error) {
				if err != nil {
					showError(err)
					return
				}
				onSuccess()
			},
		})
	}
	doPasswordLogin := func() {
		info := loginInfo.Get()
		svc, current := loginService()
		if info == nil || busy.Get() || isWaiting() || svc == nil {
			return
		}
		user := username.Get()
		pass := password.Get()
		if user == "" || pass == "" {
			errMsg.Set(locales.LoginErrEnterCredentials(cx))
			return
		}
		runAuth(current, func(ctx context.Context) error {
			return svc.Login(ctx, info.HomeserverURL, user, pass)
		}, func() { signedIn(info, locales.LoginSignedIn(cx)) })
	}

	doGuestLogin := func() {
		info := loginInfo.Get()
		svc, current := loginService()
		if info == nil || busy.Get() || isWaiting() || svc == nil {
			return
		}
		runAuth(current, func(ctx context.Context) error {
			return svc.RegisterGuest(ctx, info.HomeserverURL)
		}, func() { signedIn(info, locales.LoginGuestSignedIn(cx)) })
	}

	doTokenLogin := func() {
		info := loginInfo.Get()
		svc, current := loginService()
		if info == nil || busy.Get() || isWaiting() || svc == nil {
			return
		}
		code := strings.TrimSpace(loginCode.Get())
		if code == "" {
			errMsg.Set(locales.ErrLoginTokenEmpty(cx))
			return
		}
		runAuth(current, func(ctx context.Context) error {
			return svc.LoginWithToken(ctx, info, code)
		}, func() { signedIn(info, locales.LoginSignedIn(cx)) })
	}

	doVerify := func() {
		svc, current := loginService()
		if busy.Get() || svc == nil {
			return
		}
		key := recoveryKey.Get()
		if key == "" {
			errMsg.Set(locales.LoginErrEnterRecoveryKey(cx))
			return
		}
		runAuth(current, func(ctx context.Context) error {
			return svc.Verify(ctx, key)
		}, func() { host.Toast(locales.LoginDeviceVerified(cx)) })
	}

	openedForAdd := host.Adding != nil && host.Adding.GetUntracked()
	isAdding := func() bool {
		return openedForAdd || (host.Adding != nil && host.Adding.Get())
	}

	// Back handling reads this on every commit, so it must not see a sign-in
	// the store has not announced yet.
	loggedIn := core.NewMemo(cx, func() bool {
		host.ObserveAccount()
		st := host.Store()
		if st == nil {
			return false
		}
		var loggedIn bool
		st.WithRLock(func(s *state.Store) { loggedIn = s.Account.LoggedIn })
		return loggedIn
	})
	isVerifying := func() bool { return host.SessionErr.Get() == nil && loggedIn.Get() }

	leaveRegistration := func() {
		stopLoginWait()
		reg.reset()
		errMsg.Set("")
		registerMode.Set(false)
	}
	cancelHTTP := func() { pendingHTTP.Set("") }
	chooseVerification := func() {
		errMsg.Set("")
		verifyBy.Set(VerifyChoose)
	}
	// The outer pane owns the last step of adding an account, including its slide.
	stepBack := func() func() {
		if host.SessionErr.Get() != nil {
			return nil
		}
		if isVerifying() {
			if verification.Get().Phase == state.VerificationIdle && verifyBy.Get() != VerifyChoose {
				return chooseVerification
			}
			return nil
		}
		if pendingHTTP.Get() != "" {
			return cancelHTTP
		}
		if isWaiting() {
			return stopLoginWait
		}
		if registerMode.Get() {
			if reg.uia.Get() != nil {
				return reg.leaveStage
			}
			return leaveRegistration
		}
		info := loginInfo.Get()
		if info == nil {
			return nil
		}
		return func() {
			errMsg.Set("")
			if !tokenMode.GetUntracked() || info.LoginTokenOnly() {
				reg.reset()
				loginInfo.Set(nil)
			}
			tokenMode.Set(false)
			loginCode.Set("")
		}
	}
	active := func() bool { return !openedForAdd || host.Adding.Get() }
	canGoBack := func() bool { return !resetBusy.Get() && (isAdding() || stepBack() != nil) }
	goBack := func() {
		if next := stepBack(); next != nil {
			next()
		} else if isAdding() {
			host.CancelAdding()
		}
	}
	cx.OnBackPressWith(func() bool {
		if cx.Env().KeyboardHeight() > 0 {
			cx.DismissKeyboard()
		} else if !resetBusy.Get() {
			goBack()
		}
		return true
	}, core.BackOptions{
		Takes: func() bool {
			return active() && (cx.Env().KeyboardHeight() > 0 || resetBusy.Get() || stepBack() != nil)
		},
	})

	// Android and iOS scroll the focused field above the keyboard using its
	// pre-layout position. Shrinking the viewport would also recenter the form.
	bodyStyle := core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}
	if !kit.IsMobilePlatform(cx) {
		bodyStyle.MarginEnv.Bottom = core.EnvKeyboard
	}
	return core.View{
		StyleFunc: func() core.Style {
			style := core.Style{
				Position:   core.Relative,
				FlexGrow:   1,
				Width:      core.Pct(100),
				Height:     core.Pct(100),
				Direction:  core.Column,
				Overflow:   core.Hidden,
				PaddingEnv: core.EnvAll(core.EnvSafeArea),
				Background: kit.Roles(cx).View,
			}
			if kit.IsMobilePlatform(cx) {
				style.PaddingEnv.Bottom = core.EnvNone
				style.Padding.Bottom = cx.Env().SafeArea().Bottom
			}
			return style
		},
		Children: []core.Node{
			host.Backdrop(cx),
			host.BarBack(
				func() bool { return active() && canGoBack() },
				func() string { return locales.CommonBack(cx) },
				goBack),

			// Flat AdwHeaderBar: Back button aligned at (8, 8), theme toggle on the right
			core.View{
				StyleFunc: func() core.Style {
					pad := kit.EdgesXY(kit.Pt(cx, kit.HeaderBackInset), 0)
					if host.BarHoldsBack() {
						pad.Left = kit.Pt(cx, 16)
					}
					return core.Style{
						Height:         core.Pt(kit.Pt(cx, kit.HeaderBarHeight)),
						Direction:      core.Row,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifySpaceBetween,
						Padding:        pad,
					}
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
						Children: []core.Node{
							core.Show{
								When: func() bool { return canGoBack() && !host.BarHoldsBack() },
								Then: func(cx *core.Scope) core.Node {
									return kit.WithTestID(
										kit.BackButton(cx, func() string { return locales.CommonBack(cx) }, goBack),
										"login-back-button",
									)
								},
							},
							core.Show{
								When: isAdding,
								Then: func(cx *core.Scope) core.Node {
									return core.Text{
										ContentFunc: func() string { return locales.LoginAddAccountTitle(cx) },
										Style:       core.Style{FontSize: kit.Pt(cx, 14), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
									}
								},
							},
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 4)},
						Children: []core.Node{
							kit.WithTestID(
								kit.IconButton(cx, lucide.Globe, func() string { return locales.LoginProxyAction(cx) }, nil, func() {
									target := customServer.GetUntracked()
									if info := loginInfo.GetUntracked(); info != nil && info.HomeserverURL != "" {
										target = info.HomeserverURL
									}
									host.OpenProxy(target)
								}),
								"login-proxy-button",
							),
							kit.IconButton(cx, lucide.SunMoon, func() string { return locales.ThemeSwitchAction(cx) }, nil, func() {
								host.ToggleTheme(cx)
							}),
						},
					},
				},
			},

			// Centered AdwClamp directly on window canvas
			core.Scroll{
				TestID: "login-body",
				Style:  bodyStyle,
				Children: []core.Node{core.View{
					Style: core.Style{
						MinHeight:      core.Pct(100),
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
						Padding:        core.Edges{Left: kit.Pt(cx, 24), Right: kit.Pt(cx, 24), Bottom: kit.Pt(cx, 46)},
					},
					Children: []core.Node{
						core.View{
							Style: core.Style{
								Width:    core.Pct(100),
								MaxWidth: core.Pt(kit.Pt(cx, 380)),
								Gap:      kit.Pt(cx, 20),
							},
							Children: []core.Node{
								// Step 3: Verify device
								core.Show{
									When: isVerifying,
									Then: func(cx *core.Scope) core.Node {
										return host.VerifyDevice(cx, verification, verifyBy, recoveryKey, busy, resetBusy, errMsg, doVerify, chooseVerification)
									},
									Else: func(cx *core.Scope) core.Node {
										return core.Show{
											When: func() bool { return loginInfo.Get() == nil || host.SessionErr.Get() != nil },
											// Step 1: Homeserver introduction page
											Then: func(cx *core.Scope) core.Node {
												rows := make([]core.Node, 0, len(commonHomeservers)+1)
												for _, hs := range commonHomeservers {
													preset := hs
													rows = append(rows, kit.PrefixedActionRow(
														cx,
														nil,
														func() string { return preset.Domain },
														func() string { return preset.Description(cx) },
														core.View{
															Style: core.Style{
																Width:          core.Pt(kit.Pt(cx, 24)),
																Height:         core.Pt(kit.Pt(cx, 24)),
																AlignItems:     core.AlignCenter,
																JustifyContent: core.JustifyCenter,
															},
															Children: []core.Node{
																core.Show{
																	When: func() bool { return checkingTarget.Get() == preset.Domain },
																	Then: func(cx *core.Scope) core.Node {
																		return nsui.Spinner{
																			Size:      kit.Pt(cx, 16),
																			LineWidth: kit.Pt(cx, 2),
																			Tint:      func() core.Color { return kit.Roles(cx).Accent },
																		}
																	},
																	Else: func(cx *core.Scope) core.Node {
																		return core.Icon{
																			SVG:   lucide.ChevronRight(),
																			Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextSubtle},
																		}
																	},
																},
															},
														},
														func() { checkServer(preset.Domain, preset.Domain) },
													))
												}

												// Last row: Custom homeserver entry with in-place spinner
												rows = append(rows, kit.EntryRowWithSuffix(
													cx,
													func() string { return locales.LoginCustomHomeserver(cx) },
													func() string { return "example.org" },
													customServer,
													false,
													submitCustomServer,
													core.View{
														Style: core.Style{
															Width:          core.Pt(kit.Pt(cx, 32)),
															Height:         core.Pt(kit.Pt(cx, 32)),
															AlignItems:     core.AlignCenter,
															JustifyContent: core.JustifyCenter,
														},
														Children: []core.Node{
															core.Dynamic(func(cx *core.Scope) core.Node {
																if checkingTarget.Get() == "__custom__" {
																	return nsui.Spinner{
																		Size:      kit.Pt(cx, 16),
																		LineWidth: kit.Pt(cx, 2),
																		Tint:      func() core.Color { return kit.Roles(cx).Accent },
																	}
																}
																if customServer.hasEasterEgg() {
																	return core.Icon{SVG: lucide.Music(), Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextSubtle}}
																}
																return kit.IconButton(cx, lucide.ArrowRight, func() string { return locales.CommonContinue(cx) }, nil, submitCustomServer)
															}),
														},
													},
												))

												picker := core.View{
													Style: core.Style{Gap: kit.Pt(cx, 20)},
													Children: []core.Node{
														core.View{
															Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10)},
															Children: []core.Node{
																customServer.heading(cx),
																// Structural Matrix ID visual: @user : [ example.org ]
																core.View{
																	Style: core.Style{
																		Direction:    core.Row,
																		AlignItems:   core.AlignCenter,
																		Gap:          kit.Pt(cx, 2),
																		Padding:      core.Edges{Left: kit.Pt(cx, 12), Right: kit.Pt(cx, 6), Top: kit.Pt(cx, 5), Bottom: kit.Pt(cx, 5)},
																		CornerRadius: kit.Pt(cx, 999),
																		Background:   theme.ColorCard,
																		BorderWidth:  1,
																		BorderColor:  theme.ColorHairline,
																	},
																	Children: []core.Node{
																		core.Text{
																			Content: "@user",
																			StyleFunc: func() core.Style {
																				return core.Style{
																					FontFamily: kit.EnvFor(cx).MonoFontFamily(),
																					FontSize:   kit.Pt(cx, 13),
																					Color:      kit.Roles(cx).TextSubtle,
																				}
																			},
																		},
																		core.Text{
																			Content: ":",
																			StyleFunc: func() core.Style {
																				return core.Style{
																					FontFamily: kit.EnvFor(cx).MonoFontFamily(),
																					FontSize:   kit.Pt(cx, 13),
																					Color:      kit.Roles(cx).TextFaint,
																					Margin:     kit.EdgesXY(kit.Pt(cx, 2), 0),
																				}
																			},
																		},
																		core.View{
																			Style: core.Style{
																				Padding:      kit.EdgesXY(kit.Pt(cx, 9), kit.Pt(cx, 2)),
																				CornerRadius: kit.Pt(cx, 999),
																				Background:   theme.ColorActive,
																			},
																			Children: []core.Node{
																				core.Text{
																					ContentFunc: func() string {
																						if s := customServer.Get(); s != "" {
																							return s
																						}
																						return "example.org"
																					},
																					StyleFunc: func() core.Style {
																						return core.Style{
																							FontFamily: kit.EnvFor(cx).MonoFontFamily(),
																							FontSize:   kit.Pt(cx, 13),
																							FontWeight: core.FontWeightSemibold,
																							Color:      kit.Roles(cx).Text,
																						}
																					},
																				},
																			},
																		},
																	},
																},
															},
														},
														kit.BoxedList(cx, rows...),
													},
												}
												return core.Show{
													When: func() bool { return pendingHTTP.Get() != "" && host.SessionErr.Get() == nil },
													Then: func(cx *core.Scope) core.Node {
														return host.httpLoginWarning(cx, pendingHTTP.Get(), cancelHTTP, func() {
															target := pendingHTTP.Get()
															pendingHTTP.Set("")
															discover("__custom__", target)
														})
													},
													Else: func(*core.Scope) core.Node {
														return core.Show{
															When: func() bool { return host.SessionErr.Get() != nil },
															Then: host.Unavailable,
															Else: func(*core.Scope) core.Node { return picker },
														}
													},
												}
											},
											// Step 2: Authentication methods detected from the server
											Else: func(cx *core.Scope) core.Node {
												return core.Dynamic(func(cx *core.Scope) core.Node {
													info := loginInfo.Get()
													if info == nil {
														return core.View{}
													}
													if code := deviceCode.Get(); code != nil {
														return host.DeviceCodeStep(cx, *code, stopLoginWait)
													}
													if registerMode.Get() {
														return host.registerStepView(cx, info, reg, waitingBrowser, isWaiting, stopLoginWait, doBrowserRegister, leaveRegistration)
													}

													var children []core.Node
													children = append(children, core.View{
														Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)},
														Children: []core.Node{
															core.Text{
																ContentFunc: func() string { return locales.LoginLogInTo(cx, info.ServerName) },
																Style: core.Style{
																	FontSize:   kit.Pt(cx, 24),
																	FontWeight: core.FontWeightBold,
																	Color:      theme.ColorText,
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

													if tokenMode.Get() || info.LoginTokenOnly() {
														children = append(children, host.loginTokenEntry(cx, loginCode, busy.Get, doTokenLogin))
														return core.View{
															Style:    core.Style{Gap: kit.Pt(cx, 18)},
															Children: children,
														}
													}

													if info.SupportsBrowser() {
														methods := []core.Node{
															host.loginMethodButton(cx, func() string { return locales.LoginContinueInBrowser(cx) }, func() string { return locales.LoginWaitingForBrowser(cx) }, waitingBrowser.Get, kit.ButtonSuggested, doBrowserLogin),
														}
														if info.SupportsDeviceCode {
															methods = append(methods, host.loginMethodButton(cx, func() string { return locales.LoginWithAnotherDevice(cx) }, func() string { return locales.LoginRequestingCode(cx) }, waitingDevice.Get, kit.ButtonRegular, doDeviceLogin))
														}
														// Fixed-height slot for Cancel so the buttons never shift layout
														methods = append(methods, core.View{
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
														})
														children = append(children, core.View{
															Style:    core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 8)},
															Children: methods,
														})
													}

													if info.SupportsBrowser() && info.SupportsPassword {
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

													if info.SupportsPassword {
														btnKind := kit.ButtonSuggested
														if info.SupportsBrowser() {
															btnKind = kit.ButtonRegular
														}
														children = append(children,
															kit.BoxedList(cx,
																kit.EntryRow(cx, func() string { return locales.LoginUsername(cx) }, func() string { return "alice" }, username, false, doPasswordLogin),
																kit.EntryRow(cx, func() string { return locales.LoginPassword(cx) }, nil, password, true, doPasswordLogin),
															),
															core.View{
																Style: core.Style{AlignItems: core.AlignCenter},
																Children: []core.Node{
																	kit.PillButtonBusy(cx, func() string { return locales.LoginLogIn(cx) }, btnKind, busy.Get, doPasswordLogin),
																},
															},
														)
													}

													if info.SupportsLoginToken {
														children = append(children, core.View{
															Style: core.Style{AlignItems: core.AlignCenter},
															Children: []core.Node{
																kit.WithTestID(
																	kit.CompactButton(cx, func() string { return locales.LoginUseToken(cx) }, kit.ButtonFlat, func() {
																		stopLoginWait()
																		errMsg.Set("")
																		tokenMode.Set(true)
																	}),
																	"login-use-token",
																),
															},
														})
													}

													if info.SupportsRegistration() {
														children = append(children, core.View{
															Style: core.Style{AlignItems: core.AlignCenter},
															Children: []core.Node{
																kit.WithTestID(
																	kit.CompactButton(cx, func() string { return locales.LoginCreateAccount(cx) }, kit.ButtonFlat, func() {
																		stopLoginWait()
																		reg.open(info.PrefillUser)
																		errMsg.Set("")
																		registerMode.Set(true)
																	}),
																	"login-create-account",
																),
															},
														})
													}

													children = append(children, core.View{
														Style: core.Style{AlignItems: core.AlignCenter},
														Children: []core.Node{
															kit.WithTestID(
																kit.CompactButton(cx, func() string { return locales.LoginContinueAsGuest(cx) }, kit.ButtonFlat, doGuestLogin),
																"login-continue-guest",
															),
														},
													})

													return core.View{
														Style:    core.Style{Gap: kit.Pt(cx, 18)},
														Children: children,
													}
												})
											},
										}
									},
								},

								kit.InlineError(cx, errMsg),
							},
						},
					},
				}},
			},
		},
	}
}

// loginMethodButton is a pill button that shows an in-place spinner and a
// waiting label while its login method runs.
func (host Host) loginMethodButton(cx *core.Scope, label, waitingLabel func() string, waiting func() bool, kind kit.ButtonKind, onPress func()) core.Node {
	foreground := func() core.Color {
		if kind == kit.ButtonSuggested {
			return kit.Roles(cx).OnAccent
		}
		return kit.Roles(cx).Text
	}
	return core.View{
		OnPress: func(core.PressEvent) { onPress() },
		StyleFunc: func() core.Style {
			p := kit.Roles(cx)
			st := core.Style{
				Height:         core.Pt(kit.Pt(cx, 38)),
				MinWidth:       core.Pt(kit.Pt(cx, 240)),
				Padding:        kit.EdgesXY(kit.Pt(cx, 22), 0),
				CornerRadius:   kit.Pt(cx, 999),
				Direction:      core.Row,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				Gap:            kit.Pt(cx, 8),
			}
			if kind == kit.ButtonSuggested {
				st.Background = p.Accent
				st.Hover = &core.Style{Opacity: core.Alpha(0.9)}
			} else {
				st.Background = p.Fill
				st.Hover = &core.Style{Background: p.FillStrong}
			}
			return st
		},
		Children: []core.Node{
			core.Show{
				When: waiting,
				Then: func(cx *core.Scope) core.Node {
					return nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: foreground}
				},
			},
			core.Text{
				ContentFunc: func() string {
					if waiting() {
						return waitingLabel()
					}
					return label()
				},
				StyleFunc: func() core.Style {
					return core.Style{Color: foreground(), FontSize: kit.Pt(cx, 14), FontWeight: core.FontWeightBold}
				},
			},
		},
	}
}

// CallbackCopy is what the browser shows once it returns from signing in.
func CallbackCopy(lang, acceptLang string) mxmodel.AuthCallbackCopy {
	candidate := strings.TrimSpace(lang)
	if candidate == "" {
		candidate = strings.TrimSpace(acceptLang)
	}
	matched := locales.Catalog.Match(candidate)
	if matched == "" {
		matched = locales.Source
	}
	msgs := locales.In(matched)
	return mxmodel.AuthCallbackCopy{
		Lang:          matched,
		SignedInTitle: msgs.AuthCallbackSignedInTitle(),
		FailedTitle:   msgs.AuthCallbackFailedTitle(),
		Success:       msgs.AuthCallbackSuccess(),
		Cancelled:     msgs.AuthCallbackCancelled,
		StateMismatch: msgs.AuthCallbackStateMismatch(),
		MissingCode:   msgs.AuthCallbackMissingCode(),
		MissingToken:  msgs.AuthCallbackMissingToken(),
	}
}
