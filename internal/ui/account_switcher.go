// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"crychic/internal/backend"
	"errors"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/keywrap"
	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// accountSummaryUnread merges highlights, invites, and regular notifications
// into one total without double-counting highlights already included in
// UnreadNotifs.
func accountSummaryUnread(sum mxmodel.AccountSummary) (total int, highlight bool) {
	return max(sum.UnreadNotifs, sum.UnreadHighlights) + sum.InviteCount, sum.UnreadHighlights+sum.InviteCount > 0
}

func (a *App) backgroundAccountsUnread() (total int, highlight bool) {
	for _, sum := range a.accountSummaries() {
		if sum.Active {
			continue
		}
		n, hl := accountSummaryUnread(sum)
		total += n
		if hl {
			highlight = true
		}
	}
	return total, highlight
}

func (a *App) accountUnreadPill(testID string, counts func() (total int, highlight bool)) core.Node {
	return core.View{
		TestID: testID,
		StyleFunc: func() core.Style {
			p := a.roles()
			_, hl := counts()
			bg := p.Accent
			if hl {
				bg = p.Danger
			}
			return core.Style{
				MinWidth:       core.Pt(a.uiPt(18)),
				Height:         core.Pt(a.uiPt(18)),
				Padding:        kit.EdgesXY(a.uiPt(5), 0),
				CornerRadius:   a.uiPt(9),
				Background:     bg,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				FlexShrink:     core.NoShrink,
			}
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					n, _ := counts()
					if n > 99 {
						return "99+"
					}
					return strconv.Itoa(n)
				},
				Style: core.Style{
					FontSize:   a.uiPt(11),
					FontWeight: core.FontWeightBold,
					Color:      theme.ColorOnAccent,
				},
			},
		},
	}
}

// userAccountChip renders the userBar identity chip as the trigger for the
// account switcher popover. Left-clicking always opens the switcher; right-click
// is handled by the surrounding context menu in userBar.
func (a *App) userAccountChip(cx *core.Scope) core.Node {
	open := core.NewSignal(cx, false)
	closePopover := func() {
		open.Set(false)
	}

	displayName := func() string { return a.ownDisplayName(cx) }
	userID := func() string { return string(a.ownUserID()) }

	trigger := core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Padding:    core.Edges{Left: kit.Pt(cx, 4), Top: kit.Pt(cx, 4), Right: kit.Pt(cx, 6), Bottom: kit.Pt(cx, 4)},
			Gap:        kit.Pt(cx, 10),
			FlexGrow:   1,
			MinWidth:   core.Pt(0),
			Cursor:     core.CursorPointer,
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:      core.Pt(kit.Pt(cx, 34)),
					Height:     core.Pt(kit.Pt(cx, 34)),
					Position:   core.Relative,
					FlexShrink: core.NoShrink,
				},
				Children: []core.Node{
					a.adwAvatar(
						cx,
						a.ownAvatarMXC,
						func() string { return state.AbbrFor(displayName()) },
						func() int { return state.ColorIndexFor(userID()) },
						kit.Pt(cx, 34), kit.Pt(cx, 999), kit.Pt(cx, 13.5),
					),
					core.Show{
						When: a.loggingOut.Get,
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								TestID: "sidebar-logging-out",
								Style: core.Style{
									Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: core.Pt(kit.Pt(cx, 34)), Height: core.Pt(kit.Pt(cx, 34)),
									CornerRadius: kit.Pt(cx, 999), Background: theme.ColorRail.Faded(0.7),
									AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
								},
								Children: []core.Node{nsui.Spinner{Size: kit.Pt(cx, 18), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().Text }}},
							}
						},
					},
					// Presence dot at bottom-right when known.
					core.Show{
						When: func() bool { return a.userPresence(a.ownUserID()) != state.PresenceUnknown },
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								StyleFunc: func() core.Style {
									p := a.roles()
									return core.Style{
										Position:     core.Absolute,
										Right:        core.Pt(-1),
										Bottom:       core.Pt(-1),
										Width:        core.Pt(kit.Pt(cx, 10)),
										Height:       core.Pt(kit.Pt(cx, 10)),
										CornerRadius: kit.Pt(cx, 999),
										Background:   presenceColor(p, a.userPresence(a.ownUserID())),
										BorderWidth:  kit.Pt(cx, 2),
										BorderColor:  p.Rail,
									}
								},
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.Text{
								ContentFunc:   displayName,
								MaxLines:      1,
								EllipsizeMode: core.EllipsizeTail,
								Style: core.Style{
									MinWidth:   core.Pt(0),
									FlexShrink: core.Shrink(1),
									FontSize:   kit.Pt(cx, 13.5),
									FontWeight: core.FontWeightBold,
									Color:      theme.ColorText,
								},
							},
							core.Show{
								When: a.isGuestAccount,
								Then: func(cx *core.Scope) core.Node { return a.guestBadgePill(cx) },
							},
						},
					},
					core.Text{
						ContentFunc: userID,
						MaxLines:    1,
						Style: core.Style{
							FontSize: kit.Pt(cx, 11.5),
							Color:    theme.ColorTextSubtle,
						},
					},
				},
			},
			core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        kit.Pt(cx, 6),
					FlexShrink: core.NoShrink,
				},
				Children: []core.Node{
					core.Show{
						When: func() bool {
							if !a.showBackgroundAccountUnreadBadge() {
								return false
							}
							n, _ := a.backgroundAccountsUnread()
							return n > 0
						},
						Then: func(cx *core.Scope) core.Node {
							return a.accountUnreadPill("account-switcher-unread-badge", a.backgroundAccountsUnread)
						},
					},
					core.Show{
						When: func() bool { return a.usesUserDeck() && a.userDeckMode() == userDeckAccount },
						Then: func(icx *core.Scope) core.Node {
							return core.Icon{
								SVG: lucide.ChevronDown(),
								Style: core.Style{
									FontSize:   kit.Pt(icx, 14),
									Color:      theme.ColorText,
									FlexShrink: core.NoShrink,
								},
							}
						},
						Else: func(icx *core.Scope) core.Node {
							return core.Icon{
								SVG: lucide.ChevronsUpDown(),
								Style: core.Style{
									FontSize:   kit.Pt(icx, 14),
									Color:      theme.ColorTextSubtle,
									FlexShrink: core.NoShrink,
								},
							}
						},
					},
				},
			},
		},
	}

	isActive := func() bool {
		return open.Get() || (a.usesUserDeck() && a.userDeckMode() == userDeckAccount)
	}

	return base.Popover{
		Open: open.Get,
		OnOpenChange: func(v bool, _ base.Reason) {
			if a.usesUserDeck() {
				open.Set(false)
				if v {
					a.toggleUserDeck(userDeckAccount)
				}
				return
			}
			open.Set(v)
		},
		Placement: core.PlaceTop,
		Align:     core.AlignStart,
		Offset:    kit.Pt(cx, 8),
		Margin:    kit.Pt(cx, 8),
		LabelFunc: func() string { return locales.AccountSwitch(cx) },
		TestID:    "account-switcher-trigger",
		Tooltip: core.Show{
			When: func() bool { return !isActive() },
			Then: func(tcx *core.Scope) core.Node {
				return kit.Tooltip(func() string { return locales.AccountSwitch(tcx) })
			},
		},
		StartingStyle: kit.PopoverEnterStyle(cx, kit.MotionFromBelow),
		EndingStyle:   kit.PopoverExitStyle(),
		StyleFunc: func() core.Style {
			p := a.roles()
			bg := core.Transparent
			if isActive() {
				bg = p.Active
			}
			return core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				CornerRadius: kit.Pt(cx, 8),
				FlexGrow:     1,
				MinWidth:     core.Pt(0),
				Background:   bg,
				Hover:        &core.Style{Background: p.Hover},
			}
		},
		PopupStyleFunc: func() core.Style {
			p := a.roles()
			return core.Style{
				Width:        core.Pt(kit.Pt(cx, 312)),
				MaxWidth:     core.Pct(92),
				CornerRadius: kit.Pt(cx, 12),
				Background:   p.Popover,
				BorderWidth:  1,
				BorderColor:  p.Border,
				Overflow:     core.Hidden,
				Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: p.Shadow}},
				Transition:   kit.TransitionPopover(),
			}
		},
		Trigger: trigger,
		Children: []core.Node{
			core.Show{
				When: open.Get,
				Then: func(popCx *core.Scope) core.Node {
					return a.accountHubContent(popCx, closePopover, false)
				},
			},
		},
	}
}

func (a *App) accountSwitcherRow(cx *core.Scope, item func() mxmodel.AccountSummary, closePopover func(), multiAccount func() bool, surfaceColor func() core.Color) core.Node {
	if core.Untracked(cx, func() bool { return item().Locked }) {
		return a.lockedAccountRow(cx, item, closePopover)
	}
	idKey := core.Untracked(cx, func() string { return item().ID })
	mgr := a.accounts
	svc := func() backend.Service {
		if mgr == nil {
			return a.matrix
		}
		if sess := mgr.Session(idKey); sess != nil {
			return sess.Service
		}
		return nil
	}

	displayName := func() string {
		s := item()
		if s.DisplayName != "" {
			return s.DisplayName
		}
		if s.UserID != "" {
			return string(s.UserID)
		}
		return locales.CommonUser(cx)
	}

	highlightActive := func() bool {
		return item().Active && multiAccount != nil && multiAccount()
	}

	return core.View{
		TestID:    "account-switcher-row-" + idKey,
		LabelFunc: displayName,
		OnPress: func(core.PressEvent) {
			s := item()
			closePopover()
			if !s.Active && a.accounts != nil {
				a.switchAccount(s.ID)
			}
		},
		StyleFunc: func() core.Style {
			p := a.roles()
			bg := core.Transparent
			if highlightActive() {
				bg = p.Active
			}
			return core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          kit.Pt(cx, 10),
				Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 7)),
				CornerRadius: kit.Pt(cx, 8),
				Background:   bg,
				Hover:        &core.Style{Background: p.Hover},
			}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:      core.Pt(kit.Pt(cx, 32)),
					Height:     core.Pt(kit.Pt(cx, 32)),
					Position:   core.Relative,
					FlexShrink: core.NoShrink,
				},
				Children: []core.Node{
					a.adwAvatarForService(
						cx,
						svc,
						func() id.ContentURIString { return item().AvatarMXC },
						func() string { return state.AbbrFor(displayName()) },
						func() int { return state.ColorIndexFor(string(item().UserID)) },
						kit.Pt(cx, 32), kit.Pt(cx, 999), kit.Pt(cx, 12.5),
					),
					core.Show{
						When: func() bool { return item().Presence != state.PresenceUnknown },
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								StyleFunc: func() core.Style {
									p := a.roles()
									ring := p.Popover
									if surfaceColor != nil {
										ring = surfaceColor()
									}
									if highlightActive() {
										ring = p.Active
									}
									return core.Style{
										Position:     core.Absolute,
										Right:        core.Pt(-1),
										Bottom:       core.Pt(-1),
										Width:        core.Pt(kit.Pt(cx, 9)),
										Height:       core.Pt(kit.Pt(cx, 9)),
										CornerRadius: kit.Pt(cx, 999),
										Background:   presenceColor(p, item().Presence),
										BorderWidth:  kit.Pt(cx, 2),
										BorderColor:  ring,
									}
								},
							}
						},
					},
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 1},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.Text{
								ContentFunc:   displayName,
								MaxLines:      1,
								EllipsizeMode: core.EllipsizeTail,
								Style: core.Style{
									MinWidth:   core.Pt(0),
									FlexShrink: core.Shrink(1),
									FontSize:   kit.Pt(cx, 13.5),
									FontWeight: core.FontWeightSemibold,
									Color:      theme.ColorText,
								},
							},
							core.Show{
								When: func() bool { return item().IsGuest },
								Then: func(cx *core.Scope) core.Node { return a.guestBadgePill(cx) },
							},
						},
					},
					core.Text{
						ContentFunc: func() string { return string(item().UserID) },
						MaxLines:    1,
						Style: core.Style{
							FontSize: kit.Pt(cx, 11.5),
							Color:    theme.ColorTextMuted,
						},
					},
				},
			},
			// Trailing unread indicator or active copy + check mark.
			core.Show{
				When: func() bool { return item().Active },
				Then: func(actCx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(actCx, 6), FlexShrink: core.NoShrink},
						Children: []core.Node{
							core.View{
								TestID:    "account-switcher-copy-id",
								LabelFunc: func() string { return locales.SidebarCopyMatrixID(actCx) },
								Tooltip:   kit.Tooltip(func() string { return locales.SidebarCopyMatrixID(actCx) }),
								OnPress: func(core.PressEvent) {
									a.copyMatrixID(actCx, item().UserID)
								},
								Style: core.Style{
									Width:          core.Pt(kit.Pt(actCx, 26)),
									Height:         core.Pt(kit.Pt(actCx, 26)),
									CornerRadius:   kit.Pt(actCx, 6),
									AlignItems:     core.AlignCenter,
									JustifyContent: core.JustifyCenter,
									Cursor:         core.CursorPointer,
									Hover:          &core.Style{Background: theme.ColorHover},
								},
								Children: []core.Node{
									core.Icon{
										SVG:   lucide.Copy(),
										Style: core.Style{FontSize: kit.Pt(actCx, 13), Color: theme.ColorTextSubtle},
									},
								},
							},
							core.Icon{
								SVG:   lucide.Check(),
								Style: core.Style{FontSize: kit.Pt(actCx, 15), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
							},
						},
					}
				},
				Else: func(cx *core.Scope) core.Node {
					return core.Show{
						When: func() bool {
							s := item()
							return s.UnreadHighlights+s.InviteCount > 0 || s.UnreadNotifs > 0 || s.UnreadMessages > 0
						},
						Then: func(cx *core.Scope) core.Node {
							return core.Show{
								When: func() bool {
									n, _ := accountSummaryUnread(item())
									return n > 0
								},
								Then: func(cx *core.Scope) core.Node {
									return a.accountUnreadPill("", func() (int, bool) {
										return accountSummaryUnread(item())
									})
								},
								Else: func(cx *core.Scope) core.Node {
									return core.View{
										Style: core.Style{
											Width:        core.Pt(kit.Pt(cx, 7)),
											Height:       core.Pt(kit.Pt(cx, 7)),
											CornerRadius: kit.Pt(cx, 999),
											Background:   theme.ColorTextSubtle,
											FlexShrink:   core.NoShrink,
										},
									}
								},
							}
						},
					}
				},
			},
		},
	}
}

// Rebuild the row on unlock so it binds to the newly opened avatar service.
func accountRowKey(s mxmodel.AccountSummary) string {
	if s.Locked {
		return "locked:" + s.ID
	}
	return s.ID
}

func (a *App) lockedAccountRow(cx *core.Scope, item func() mxmodel.AccountSummary, closePopover func()) core.Node {
	accountID := core.Untracked(cx, func() string { return item().ID })
	primary := func() string {
		s := item()
		if s.DisplayName != "" {
			return s.DisplayName
		}
		if s.UserID != "" {
			return string(s.UserID)
		}
		return locales.CommonUser(cx)
	}
	label := func() string {
		s := item()
		if s.UserID != "" {
			return string(s.UserID)
		}
		return primary()
	}
	unlocking := func() bool { return item().Unlocking }
	secondary := func() string {
		if unlocking() {
			return locales.StartupUnlocking(cx)
		}
		s := item()
		if s.DisplayName != "" && s.UserID != "" {
			return string(s.UserID)
		}
		return ""
	}
	remove := kit.IconButton(cx, lucide.Trash, func() string { return locales.LockedAccountRemove(cx) + ", " + label() }, nil, func() {
		target := removeLockedTarget{ID: accountID, Label: label()}
		if closePopover != nil {
			closePopover()
		}
		a.openRemoveLockedAccountDialog(target)
	})
	remove.TestID = "account-remove-locked-" + accountID
	remove.Disabled = unlocking
	mainChildren := []core.Node{
		core.View{
			Style: core.Style{
				Width:          core.Pt(kit.Pt(cx, 32)),
				Height:         core.Pt(kit.Pt(cx, 32)),
				CornerRadius:   kit.Pt(cx, 999),
				Background:     theme.ColorFill,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
				FlexShrink:     core.NoShrink,
			},
			Children: []core.Node{
				core.Show{When: unlocking, Then: func(*core.Scope) core.Node {
					return nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().TextSecondary }}
				}, Else: func(*core.Scope) core.Node {
					return core.Icon{SVG: lucide.Lock(), Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary}}
				}},
			},
		},
		core.View{Style: core.Style{Direction: core.Column, Gap: kit.Pt(cx, 1), FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{ContentFunc: primary, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: core.Style{FontSize: kit.Pt(cx, 13.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorText}},
			core.Show{When: func() bool { return secondary() != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{ContentFunc: secondary, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: core.Style{FontSize: kit.Pt(cx, 11.5), Color: theme.ColorTextMuted}}
			}},
		}},
	}
	if closePopover != nil {
		mainChildren = append(mainChildren, core.Show{
			When: func() bool { return !unlocking() },
			Then: func(cx *core.Scope) core.Node {
				return core.Text{
					ContentFunc: func() string { return locales.AccountSwitcherUnlock(cx) },
					Style:       core.Style{FontSize: kit.Pt(cx, 12.5), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
				}
			},
		})
	}
	main := core.View{
		TestID:    "account-unlock-" + accountID,
		LabelFunc: func() string { return label() + ", " + locales.AccountSwitcherUnlock(cx) },
		Disabled:  func() bool { return unlocking() || a.passphraseLocked() },
		OnPress: func(core.PressEvent) {
			if a.passphraseLocked() {
				return
			}
			mgr := a.accounts
			go func() { a.handleUnlockError(mgr.RetryUnlock(context.Background(), accountID)) }()
		},
		Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10), Padding: kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 7)), CornerRadius: kit.Pt(cx, 8), Hover: &core.Style{Background: theme.ColorHover}},
		Children: mainChildren,
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 2)}, Children: []core.Node{main, remove}}
}

func (a *App) handleUnlockError(err error) {
	if err == nil {
		return
	}
	a.postToRoot(func(root *core.Scope) {
		if info, blocked := DowngradeInfoFromError(err, ""); blocked {
			a.SetStartupDowngrade(info)
			return
		}
		a.showToast(locales.StartupUnlockPermissionToast(root))
	})
}

func (a *App) passphraseLocked() bool {
	if a.accountRev != nil {
		_ = a.accountRev.Get()
	}
	return a.accounts != nil && a.accounts.PassphraseEnabled() && !a.accounts.PassphraseUnlocked()
}

func (a *App) lockedAccountsView(cx *core.Scope) core.Node {
	retryingAll := core.NewSignal(cx, false)
	pass := core.NewSignal(cx, "")
	errMsg := core.NewSignal(cx, "")
	unlockingAny := func() bool {
		if retryingAll.Get() {
			return true
		}
		for _, s := range a.accountSummaries() {
			if s.Unlocking {
				return true
			}
		}
		return false
	}
	retryAll := func() {
		retryingAll.Set(true)
		mgr := a.accounts
		go func() {
			a.handleUnlockError(mgr.RetryUnlockAll(context.Background()))
			cx.Post(func() { retryingAll.Set(false) })
		}()
	}
	unlockPassphrase := func() {
		if unlockingAny() {
			return
		}
		p := pass.Get()
		if p == "" {
			errMsg.Set(locales.SettingsSecurityPassphraseEmpty(cx))
			return
		}
		mgr := a.accounts
		if mgr == nil {
			return
		}
		retryingAll.Set(true)
		errMsg.Set("")
		go func() {
			err := mgr.UnlockPassphrase(context.Background(), p)
			cx.Post(func() {
				retryingAll.Set(false)
				switch {
				case err == nil:
					pass.Set("")
					errMsg.Set("")
				case func() bool {
					info, blocked := DowngradeInfoFromError(err, "")
					if blocked {
						a.SetStartupDowngrade(info)
					}
					return blocked
				}():
				case errors.Is(err, keywrap.ErrWrongPassphrase):
					errMsg.Set(locales.SettingsSecurityPassphraseWrong(cx))
				default:
					errMsg.Set(locales.StartupUnlockPassphraseFailed(cx))
				}
			})
		}()
	}
	passphraseBox := core.Show{
		When: a.passphraseLocked,
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Width: core.Pct(100), Gap: kit.Pt(cx, 8)},
				Children: []core.Node{
					kit.BoxedList(cx,
						kit.EntryRow(cx, func() string { return locales.SettingsSecurityPassphraseField(cx) }, nil, pass, true, unlockPassphrase),
					),
					kit.InlineError(cx, errMsg),
				},
			}
		},
	}
	list := core.View{
		Style: core.Style{Width: core.Pct(100), MaxHeight: core.Pt(kit.Pt(cx, 240)), Padding: core.All(kit.Pt(cx, 4)), Background: theme.ColorCard, CornerRadius: kit.Pt(cx, 12)},
		Children: []core.Node{core.Scroll{Style: core.Style{MaxHeight: core.Pt(kit.Pt(cx, 232))}, Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Column, Gap: kit.Pt(cx, 2)},
				Children: []core.Node{
					core.Each(a.accountSummaries, accountRowKey, func(rowCx *core.Scope, item func() mxmodel.AccountSummary, _ func() int) core.Node {
						return a.lockedAccountRow(rowCx, item, nil)
					}),
				},
			},
		}}},
	}
	actions := core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: kit.Pt(cx, 10), Margin: core.Edges{Top: kit.Pt(cx, 4)}},
		Children: []core.Node{
			core.Show{
				When: func() bool { return canQuit(cx) },
				Then: func(cx *core.Scope) core.Node {
					return kit.CompactButton(cx, func() string { return locales.CommonQuit(cx) }, kit.ButtonRegular, cx.Quit)
				},
			},
			core.Show{
				When: a.passphraseLocked,
				Then: func(cx *core.Scope) core.Node {
					return kit.CompactButtonBusy(cx, func() string { return locales.StartupUnlockPassphraseAction(cx) }, kit.ButtonSuggested, unlockingAny, unlockingAny, unlockPassphrase)
				},
				Else: func(cx *core.Scope) core.Node {
					return kit.CompactButtonBusy(cx, func() string { return locales.StartupUnlockRetryAll(cx) }, kit.ButtonSuggested, unlockingAny, unlockingAny, retryAll)
				},
			},
		},
	}
	content := core.View{
		Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 14), Width: core.Pct(100), MaxWidth: core.Pt(kit.Pt(cx, 440))},
		Children: []core.Node{
			core.Icon{SVG: lucide.Lock(), Style: core.Style{FontSize: kit.Pt(cx, 48), Color: theme.ColorTextFaint}},
			core.Text{ContentFunc: func() string { return locales.StartupLockedTitle(cx) }, Style: core.Style{FontSize: kit.Pt(cx, 20), FontWeight: core.FontWeightBold, Color: theme.ColorText, TextAlign: core.TextAlignCenter}},
			core.Text{ContentFunc: func() string {
				if a.passphraseLocked() {
					return locales.StartupUnlockPassphraseDesc(cx)
				}
				return locales.StartupUnlockFailedDesc(cx)
			}, Style: core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorTextMuted, TextAlign: core.TextAlignCenter}},
			passphraseBox,
			list,
			actions,
		},
	}
	return core.Scroll{
		Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MarginEnv: core.EnvEdges{Bottom: core.EnvKeyboard}},
		Behavior: core.ScrollBehavior{KeyboardShouldPersistTaps: core.KeyboardTapsHandled},
		Children: []core.Node{core.View{
			Style:    core.Style{MinHeight: core.Pct(100), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(kit.Pt(cx, 32))},
			Children: []core.Node{content},
		}},
	}
}

type removeLockedTarget struct{ ID, Label string }

func (a *App) openRemoveLockedAccountDialog(target removeLockedTarget) {
	presentActionPopup(a, "remove-locked-account", target, func(ctl *actionPopupCtl[removeLockedTarget]) actionPopupSpec {
		cx := ctl.Cx
		return actionPopupSpec{
			Title:         func() string { return locales.LockedAccountRemoveTitle(cx) },
			Padding:       core.Edges{Left: kit.Pt(cx, 20), Right: kit.Pt(cx, 20), Top: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 8)},
			Gap:           kit.Pt(cx, 12),
			DisableCancel: true,
			Body: []core.Node{
				core.Text{
					ContentFunc: func() string { return locales.LockedAccountRemoveDesc(cx, ctl.Target().Label) },
					Style:       core.Style{FontSize: kit.Pt(cx, 13.5), LineHeight: kit.Pt(cx, 20), Color: theme.ColorTextSecondary},
				},
			},
			ConfirmLabel: func() string { return locales.LockedAccountRemoveConfirm(cx) },
			ConfirmStyle: kit.ButtonDestructive,
			Prepare: func() (func(context.Context) error, func()) {
				t, mgr := ctl.Target(), a.accounts
				return func(ctx context.Context) error {
						return mgr.RemoveLockedAccount(ctx, t.ID)
					}, func() {
						a.accountRev.Update(func(n uint64) uint64 { return n + 1 })
						a.notifyServiceChanged()
						if mgr.AccountCount() == 0 {
							a.reconcileActiveSession()
						}
					}
			},
			OnError: func(error) bool {
				ctl.ErrText.Set(locales.LockedAccountRemoveFailed(cx))
				return true
			},
		}
	})
}
