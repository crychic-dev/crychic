// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/mxrich"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

func (s *settingsState) profilePage(cx *core.Scope) core.Node {
	presenceOptions := []adwToggleOption{
		s.presenceModeOption(func() string { return locales.SettingsPresenceAutomatic(cx) }, config.PresenceAutomatic),
		s.presenceModeOption(func() string { return locales.DetailsPresenceOnline(cx) }, config.PresenceOnline),
		s.presenceModeOption(func() string { return locales.SettingsPresenceAway(cx) }, config.PresenceAway),
		s.presenceModeOption(func() string { return locales.DetailsPresenceOffline(cx) }, config.PresenceOffline),
	}
	uid := s.app.ownUserID()
	uidStr := string(uid)

	return core.View{
		Style: core.Style{Padding: core.Edges{Left: kit.Pt(cx, 20), Top: kit.Pt(cx, 4), Right: kit.Pt(cx, 20), Bottom: kit.Pt(cx, 20)}, Gap: kit.Pt(cx, 18)},
		Children: []core.Node{
			// Profile card: banner (click to change), clickable avatar, inline
			// editable name, @user : [server], connection and status.
			s.app.adwProfileCard(cx, profileCard{
				Banner:  func() id.ContentURIString { return s.accountSnapshot().BannerMXC },
				Seed:    uidStr,
				Rounded: true,
				Inset:   kit.Pt(cx, 4),
				OnBanner: func(bool) {
					if s.serverCaps().CanSetBanner {
						s.pickBanner()
					}
				},
				BannerTooltip: func() string {
					if s.serverCaps().CanSetBanner {
						return locales.SettingsChangeBanner(cx)
					}
					return ""
				},
				BannerBusy:   s.uploadingBanner.Get,
				AvatarRadius: kit.Pt(cx, profileAvatarSize/2),
				Avatar: core.View{
					Tooltip: core.Show{
						When: func() bool { return s.serverCaps().CanSetAvatar },
						Then: func(cx *core.Scope) core.Node {
							return s.app.tooltipFunc(func() string { return locales.SettingsChangeAvatar(cx) })
						},
					},
					OnPress: func(core.PressEvent) {
						if s.serverCaps().CanSetAvatar {
							s.pickAvatar()
						}
					},
					StyleFunc: func() core.Style {
						st := core.Style{Position: core.Relative, FlexShrink: core.NoShrink}
						if s.serverCaps().CanSetAvatar {
							st.Hover = &core.Style{Opacity: core.Alpha(0.85)}
						}
						return st
					},
					Children: []core.Node{
						s.app.adwAvatar(
							cx,
							func() id.ContentURIString { return s.accountSnapshot().AvatarMXC },
							func() string { return state.AbbrFor(s.accountSnapshot().DisplayName) },
							func() int { return state.ColorIndexFor(string(s.accountSnapshot().UserID)) },
							kit.Pt(cx, profileAvatarSize), kit.Pt(cx, 999), kit.Pt(cx, 28),
						),
						core.Show{
							When: s.uploadingAvatar.Get,
							Then: func(cx *core.Scope) core.Node {
								return core.View{
									Style: core.Style{
										Position:       core.Absolute,
										Top:            core.Pt(0),
										Left:           core.Pt(0),
										Width:          core.Pt(kit.Pt(cx, profileAvatarSize)),
										Height:         core.Pt(kit.Pt(cx, profileAvatarSize)),
										CornerRadius:   kit.Pt(cx, profileAvatarSize/2),
										Background:     core.RGBA(0x000000, 0.45),
										AlignItems:     core.AlignCenter,
										JustifyContent: core.JustifyCenter,
									},
									Children: []core.Node{
										nsui.Spinner{Size: kit.Pt(cx, 18), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return s.app.roles().Accent }},
									},
								}
							},
						},
					},
				},
				Trailing: []core.Node{
					s.app.shareQRButton(cx, func() *shareQR { return s.app.ownShareQR() }),
					s.app.adwCopyButton(cx, func() string { return locales.SidebarCopyMatrixID(cx) }, func() {
						s.cx.SetClipboard(uidStr)
						s.app.showToast(locales.SidebarCopiedMatrixID(cx))
					}),
					core.Dynamic(func(cx *core.Scope) core.Node {
						caps := s.serverCaps()
						if !caps.CanSetAvatar && !caps.CanSetBanner {
							return nil
						}
						snap := s.accountSnapshot()
						var items []core.Node
						if caps.CanSetAvatar {
							items = append(items, s.app.adwContextMenuItemFunc(lucide.Upload, func() string { return locales.SettingsChangeAvatar(cx) }, s.pickAvatar))
							if snap.AvatarMXC != "" {
								items = append(items, s.app.adwContextMenuDestructiveItemFunc(lucide.Trash, func() string { return locales.SettingsRemoveAvatar(cx) }, s.clearAvatar))
							}
						}
						if caps.CanSetAvatar && caps.CanSetBanner {
							items = append(items, s.app.adwContextMenuSeparator())
						}
						if caps.CanSetBanner {
							items = append(items, s.app.adwContextMenuItemFunc(lucide.Upload, func() string { return locales.SettingsChangeBanner(cx) }, s.pickBanner))
							if snap.BannerMXC != "" {
								items = append(items, s.app.adwContextMenuDestructiveItemFunc(lucide.Trash, func() string { return locales.SettingsRemoveBanner(cx) }, s.clearBanner))
							}
						}
						trigger := core.View{
							Style: core.Style{
								Width:          core.Pt(kit.Pt(cx, 32)),
								Height:         core.Pt(kit.Pt(cx, 32)),
								CornerRadius:   kit.Pt(cx, 8),
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
								Hover:          &core.Style{Background: theme.ColorHover},
								Active:         &core.Style{Background: theme.ColorActive},
							},
							Children: []core.Node{
								core.Icon{
									SVG:   lucide.Ellipsis(),
									Style: core.Style{FontSize: kit.Pt(cx, 16), Color: theme.ColorTextSecondary},
								},
							},
						}
						return s.app.adwDropdownMenu(
							core.Style{FlexShrink: core.NoShrink},
							core.AlignEnd,
							func() string { return locales.SidebarEditProfile(cx) },
							"profile-media-menu",
							trigger,
							items...,
						)
					}),
				},
				Meta: []core.Node{
					core.Show{
						When: s.editingName.Get,
						Then: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), MinWidth: core.Pt(0)},
								Children: []core.Node{
									core.Func(func(*core.Scope) core.Node {
										nameInputRef := new(core.Ref)
										return core.View{
											NoFocus: true,
											OnPress: func(core.PressEvent) { nameInputRef.Focus() },
											Style: core.Style{
												FlexGrow:       1,
												FlexShrink:     core.Shrink(1),
												FlexBasis:      core.Pt(0),
												MinWidth:       core.Pt(0),
												Height:         core.Pt(kit.Pt(cx, 32)),
												Padding:        kit.EdgesXY(kit.Pt(cx, 10), 0),
												CornerRadius:   kit.Pt(cx, 7),
												Background:     theme.ColorField,
												BorderWidth:    1,
												BorderColor:    theme.ColorFocus,
												JustifyContent: core.JustifyCenter,
											},
											Children: []core.Node{
												s.app.adwTextInputMenu(cx, textInputMenuOptions{
													Ref: nameInputRef,
												}, core.Input{
													Ref:             nameInputRef,
													Value:           s.displayNameInput.Get,
													PlaceholderFunc: func() string { return locales.SettingsDisplayName(cx) },
													OnChange:        func(v string) { s.displayNameInput.Set(v) },
													OnSubmit:        func(string) { s.saveDisplayName() },
													Style:           core.Style{FontSize: kit.Pt(cx, 14), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
												}),
											},
										}
									}),
									core.Show{
										When: s.savingName.Get,
										Then: func(cx *core.Scope) core.Node {
											return adwRowTrailingIcon(cx, nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return s.app.roles().Accent }})
										},
										Else: func(cx *core.Scope) core.Node {
											return core.View{
												LabelFunc: func() string { return locales.SettingsSaveDisplayName(cx) },
												Tooltip:   s.app.tooltipFunc(func() string { return locales.SettingsSaveDisplayName(cx) }),
												OnPress:   func(core.PressEvent) { s.saveDisplayName() },
												StyleFunc: func() core.Style {
													p := s.app.roles()
													bg := p.Hover
													if s.hasNameChanges() {
														bg = p.Accent
													}
													return core.Style{
														Width:          core.Pt(kit.Pt(cx, 32)),
														Height:         core.Pt(kit.Pt(cx, 32)),
														CornerRadius:   kit.Pt(cx, 7),
														Background:     bg,
														FlexShrink:     core.NoShrink,
														AlignItems:     core.AlignCenter,
														JustifyContent: core.JustifyCenter,
													}
												},
												Children: []core.Node{
													core.Icon{
														SVG: lucide.Check(),
														StyleFunc: func() core.Style {
															p := s.app.roles()
															c := p.TextMuted
															if s.hasNameChanges() {
																c = p.OnAccent
															}
															return core.Style{FontSize: kit.Pt(cx, 15), Color: c}
														},
													},
												},
											}
										},
									},
									s.app.adwIconButtonFunc(cx, lucide.X, func() string { return locales.CommonCancel(cx) }, nil, s.cancelEditName),
								},
							}
						},
						Else: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 4), MinWidth: core.Pt(0)},
								Children: []core.Node{
									core.View{
										OnPress: func(core.PressEvent) { s.startEditName() },
										Style:   core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
										Children: []core.Node{
											core.Text{
												ContentFunc: func() string {
													if n := s.accountSnapshot().DisplayName; n != "" {
														return n
													}
													return locales.CommonUser(cx)
												},
												MaxLines: 1,
												Style:    core.Style{FontSize: kit.Pt(cx, 17), FontWeight: core.FontWeightBold, Color: theme.ColorText},
											},
										},
									},
									core.Show{
										When: func() bool { return s.serverCaps().CanSetDisplayName },
										Then: func(cx *core.Scope) core.Node {
											return core.View{
												LabelFunc: func() string { return locales.SettingsEditDisplayName(cx) },
												Tooltip:   s.app.tooltipFunc(func() string { return locales.SettingsEditDisplayName(cx) }),
												OnPress:   func(core.PressEvent) { s.startEditName() },
												Style: core.Style{
													Width:          core.Pt(kit.Pt(cx, 26)),
													Height:         core.Pt(kit.Pt(cx, 26)),
													CornerRadius:   kit.Pt(cx, 6),
													FlexShrink:     core.NoShrink,
													AlignItems:     core.AlignCenter,
													JustifyContent: core.JustifyCenter,
													Hover:          &core.Style{Background: theme.ColorHover},
												},
												Children: []core.Node{
													core.Icon{
														SVG:   lucide.Pencil(),
														Style: core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorTextMuted},
													},
												},
											}
										},
									},
								},
							}
						},
					},
					s.app.adwProfileAddressLine(s.app.adwMatrixIDHandle(uidStr), s.app.adwProfilePresence(s.app.userPresenceLabel(cx, uid), s.app.userPresenceDot(uid))),
					s.app.adwProfileStatusLine(s.ownStatus),
				},
			}),
			// Profile fields (Bio, Pronouns, Time Zone)
			core.Func(func(cx *core.Scope) core.Node {
				canSetBio := core.NewMemo(cx, func() bool { return s.serverCaps().CanSetBio })
				hasReadOnlyBio := core.NewMemo(cx, func() bool { return !canSetBio.Get() && strings.TrimSpace(s.ownBio()) != "" })
				canSetPronouns := core.NewMemo(cx, func() bool { return s.serverCaps().CanSetPronouns })
				hasReadOnlyPronouns := core.NewMemo(cx, func() bool { return !canSetPronouns.Get() && s.ownPronouns() != "" })
				canSetTZ := core.NewMemo(cx, func() bool { return s.serverCaps().CanSetTimeZone })
				hasReadOnlyTZ := core.NewMemo(cx, func() bool { return !canSetTZ.Get() && s.ownTimeZone() != "" })
				bioRow := func(cx *core.Scope) core.Node {
					bioHandle := newRichEditorHandle()
					return core.View{
						NoFocus: true,
						OnPress: func(core.PressEvent) { bioHandle.Focus() },
						Style: core.Style{
							Padding: core.Edges{Left: kit.Pt(cx, 14), Right: kit.Pt(cx, 10), Top: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 8)},
							Gap:     kit.Pt(cx, 4),
							Hover:   &core.Style{Background: theme.ColorHover},
						},
						Children: []core.Node{
							core.View{
								Style: core.Style{
									Direction:      core.Row,
									AlignItems:     core.AlignCenter,
									JustifyContent: core.JustifySpaceBetween,
									Gap:            kit.Pt(cx, 8),
								},
								Children: []core.Node{
									core.Text{
										ContentFunc: func() string { return locales.SettingsBio(cx) },
										MaxLines:    1,
										Style: core.Style{
											FontSize:   kit.Pt(cx, 11.5),
											FontWeight: core.FontWeightMedium,
											Color:      theme.ColorTextMuted,
											FlexShrink: core.NoShrink,
										},
									},
									core.Show{
										When: func() bool { return s.bioErr.Get() != "" },
										Then: func(cx *core.Scope) core.Node {
											return core.View{
												Tooltip: s.app.tooltipFunc(s.bioErr.Get),
												Style:   core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
												Children: []core.Node{
													core.Text{
														TestID:      "settings-bio-error",
														ContentFunc: s.bioErr.Get,
														MaxLines:    1,
														Style: core.Style{
															FontSize:   kit.Pt(cx, 11.5),
															FontWeight: core.FontWeightMedium,
															Color:      theme.ColorDanger,
														},
													},
												},
											}
										},
									},
								},
							},
							core.View{
								Style: core.Style{
									Direction:  core.Row,
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(cx, 8),
								},
								Children: []core.Node{
									s.app.compactRichEditor(cx, compactRichEditorOptions{
										TestID:          "settings-bio-input",
										Handle:          bioHandle,
										Draft:           s.bioInput.Get,
										PlaceholderFunc: func() string { return locales.SettingsBioPlaceholder(cx) },
										OnDraftChange: func(v mxrich.Draft) {
											s.bioDirty = true
											s.bioErr.Set("")
											s.bioInput.Set(v)
										},
									}),
									core.Show{
										When: s.savingBio.Get,
										Then: func(cx *core.Scope) core.Node {
											return adwRowTrailingIcon(cx, nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return s.app.roles().Accent }})
										},
										Else: func(cx *core.Scope) core.Node {
											return core.View{
												Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 2), FlexShrink: core.NoShrink},
												Children: []core.Node{
													core.Show{
														When: func() bool { return !s.bioInput.Get().Trimmed().Equal(s.ownBioDraft()) },
														Then: func(cx *core.Scope) core.Node {
															return s.app.adwIconButtonFunc(
																cx,
																lucide.Check,
																func() string { return locales.SettingsSaveBio(cx) },
																nil,
																func() { s.saveBio(s.bioInput.Get()) },
															)
														},
													},
													core.Show{
														When: func() bool { return strings.TrimSpace(s.ownBio()) != "" },
														Then: func(cx *core.Scope) core.Node {
															return s.app.adwIconButtonFunc(
																cx,
																lucide.X,
																func() string { return locales.SettingsClearBio(cx) },
																nil,
																func() { s.saveBio(mxrich.Draft{}) },
															)
														},
													},
												},
											}
										},
									},
								},
							},
						},
					}
				}
				pronounsRow := func(cx *core.Scope) core.Node {
					inputRef := new(core.Ref)
					return core.View{
						NoFocus: true,
						OnPress: func(core.PressEvent) { inputRef.Focus() },
						Style: core.Style{
							Padding: core.Edges{Left: kit.Pt(cx, 14), Right: kit.Pt(cx, 10), Top: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 8)},
							Gap:     kit.Pt(cx, 4),
							Hover:   &core.Style{Background: theme.ColorHover},
						},
						Children: []core.Node{
							core.View{
								Style: core.Style{
									Direction:      core.Row,
									AlignItems:     core.AlignCenter,
									JustifyContent: core.JustifySpaceBetween,
									Gap:            kit.Pt(cx, 8),
								},
								Children: []core.Node{
									core.Text{
										ContentFunc: func() string { return locales.SettingsPronouns(cx) },
										MaxLines:    1,
										Style: core.Style{
											FontSize:   kit.Pt(cx, 11.5),
											FontWeight: core.FontWeightMedium,
											Color:      theme.ColorTextMuted,
											FlexShrink: core.NoShrink,
										},
									},
									core.Show{
										When: func() bool { return s.pronounsErr.Get() != "" },
										Then: func(cx *core.Scope) core.Node {
											return core.View{
												Tooltip: s.app.tooltipFunc(s.pronounsErr.Get),
												Style:   core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
												Children: []core.Node{
													core.Text{
														TestID:      "settings-pronouns-error",
														ContentFunc: s.pronounsErr.Get,
														MaxLines:    1,
														Style: core.Style{
															FontSize:   kit.Pt(cx, 11.5),
															FontWeight: core.FontWeightMedium,
															Color:      theme.ColorDanger,
														},
													},
												},
											}
										},
									},
								},
							},
							core.View{
								Style: core.Style{
									Direction:  core.Row,
									AlignItems: core.AlignCenter,
									Gap:        kit.Pt(cx, 8),
								},
								Children: []core.Node{
									s.app.adwTextInputMenu(cx, textInputMenuOptions{
										Ref: inputRef,
										Style: core.Style{
											FlexGrow:   1,
											FlexShrink: core.Shrink(1),
											FlexBasis:  core.Pt(0),
											MinWidth:   core.Pt(0),
										},
									}, core.Input{
										Ref:             inputRef,
										TestID:          "settings-pronouns-input",
										Value:           s.pronounsInput.Get,
										PlaceholderFunc: func() string { return locales.SettingsPronounsPlaceholder(cx) },
										OnChange: func(v string) {
											s.pronounsDirty = true
											s.pronounsErr.Set("")
											s.pronounsInput.Set(v)
										},
										OnSubmit: func(string) { s.savePronouns(s.pronounsInput.Get()) },
										Style: core.Style{
											Height:   core.Pt(kit.Pt(cx, 24)),
											FontSize: kit.Pt(cx, 14),
											Color:    theme.ColorText,
										},
									}),
									core.Show{
										When: s.savingPronouns.Get,
										Then: func(cx *core.Scope) core.Node {
											return adwRowTrailingIcon(cx, nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return s.app.roles().Accent }})
										},
										Else: func(cx *core.Scope) core.Node {
											return core.View{
												Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 2), FlexShrink: core.NoShrink},
												Children: []core.Node{
													core.Show{
														When: func() bool { return strings.TrimSpace(s.pronounsInput.Get()) != "" },
														Then: func(cx *core.Scope) core.Node {
															return s.app.adwIconButtonFunc(cx, lucide.Check, func() string { return locales.SettingsSavePronouns(cx) }, nil, func() { s.savePronouns(s.pronounsInput.Get()) })
														},
													},
													core.Show{
														When: func() bool { return s.ownPronouns() != "" },
														Then: func(cx *core.Scope) core.Node {
															return s.app.adwIconButtonFunc(cx, lucide.X, func() string { return locales.SettingsClearPronouns(cx) }, nil, func() { s.savePronouns("") })
														},
													},
												},
											}
										},
									},
								},
							},
						},
					}
				}
				timeZoneRow := s.timeZoneRow
				return core.Dynamic(func(cx *core.Scope) core.Node {
					rows := make([]core.Node, 0, 3)
					if canSetBio.Get() {
						rows = append(rows, bioRow(cx))
					} else if hasReadOnlyBio.Get() {
						rows = append(rows, s.app.adwActionRowFunc(
							cx,
							func() string { return locales.SettingsBio(cx) },
							s.ownBio,
							nil,
							nil,
						))
					}
					if canSetPronouns.Get() {
						rows = append(rows, pronounsRow(cx))
					} else if hasReadOnlyPronouns.Get() {
						rows = append(rows, s.app.adwActionRowFunc(
							cx,
							func() string { return locales.SettingsPronouns(cx) },
							s.ownPronouns,
							nil,
							nil,
						))
					}
					if canSetTZ.Get() {
						rows = append(rows, timeZoneRow(cx))
					} else if hasReadOnlyTZ.Get() {
						rows = append(rows, s.app.adwActionRowFunc(
							cx,
							func() string { return locales.DetailsLocalTime(cx) },
							func() string {
								_, zoneText, ok := format.UserLocalTime(locales.For(cx), s.ownTimeZone(), s.app.now())
								if !ok {
									return ""
								}
								return zoneText
							},
							core.Text{
								ContentFunc: func() string {
									clockText, _, ok := format.UserLocalTime(locales.For(cx), s.ownTimeZone(), s.app.now())
									if !ok {
										return ""
									}
									return clockText
								},
								MaxLines: 1,
								Style:    core.Style{FontSize: kit.Pt(cx, 14), FontWeight: core.FontWeightSemibold, Color: theme.ColorText, FlexShrink: core.NoShrink},
							},
							nil,
						))
					}
					if len(rows) == 0 {
						return nil
					}
					return s.app.adwPreferencesGroupFunc(cx, func() string { return locales.SettingsGroupAccount(cx) }, nil, rows...)
				})
			}),
			s.app.adwPreferencesGroupFunc(cx, func() string { return locales.SettingsGroupPresence(cx) }, nil,
				s.app.adwEntryRowWithSuffixFunc(
					cx,
					func() string { return locales.SettingsStatusMessage(cx) },
					func() string { return locales.SettingsStatusPlaceholder(cx) },
					s.statusInput, false,
					func() { s.saveStatus(s.statusInput.Get()) },
					core.Show{
						When: s.savingStatus.Get,
						Then: func(cx *core.Scope) core.Node {
							return adwRowTrailingIcon(cx, nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return s.app.roles().Accent }})
						},
						Else: func(cx *core.Scope) core.Node {
							return core.Show{
								When: func() bool { return strings.TrimSpace(s.statusInput.Get()) != s.ownStatus() },
								Then: func(cx *core.Scope) core.Node {
									return s.app.adwIconButtonFunc(cx, lucide.Check, func() string { return locales.SettingsSetStatus(cx) }, nil, func() { s.saveStatus(s.statusInput.Get()) })
								},
								Else: func(cx *core.Scope) core.Node {
									return core.Show{
										When: func() bool { return s.ownStatus() != "" },
										Then: func(cx *core.Scope) core.Node {
											return s.app.adwIconButtonFunc(cx, lucide.X, func() string { return locales.SettingsClearStatus(cx) }, nil, func() { s.saveStatus("") })
										},
									}
								},
							}
						},
					},
				),
				core.View{
					Children: []core.Node{
						s.app.lockable(cx, "presence.mode", func() string { return locales.SettingsPresenceMode(cx) }, activeToggleLabel(presenceOptions), s.app.adwTitledToggleRow(cx, func() string { return locales.SettingsPresenceMode(cx) }, presenceOptions)),
						core.Show{
							When: func() bool { return s.app.presenceMode.Get() == config.PresenceAutomatic },
							Then: func(cx *core.Scope) core.Node {
								choiceLabel := func(minutes int) string {
									if minutes == 0 {
										return locales.SettingsAutoAwayNever(cx)
									}
									return locales.SettingsAutoAwayMinutes(cx, minutes)
								}
								items := make([]core.Node, 0, len(config.AutoAwayChoices))
								for _, minutes := range config.AutoAwayChoices {
									items = append(items, s.app.adwContextMenuRadioItemFunc(
										nil,
										func() string { return choiceLabel(minutes) },
										func() bool { return s.app.autoAwayMinutes.Get() == minutes },
										func() { s.app.setPresencePrefs(s.app.presenceMode.Get(), minutes) },
									))
								}
								trigger := core.View{
									Style: core.Style{
										Direction:  core.Row,
										AlignItems: core.AlignCenter,
										Width:      core.Pct(100),
										MinHeight:  core.Pt(kit.Pt(cx, 48)),
										Padding:    kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 10)),
										Gap:        kit.Pt(cx, 12),
										Hover:      &core.Style{Background: theme.ColorHover},
										Active:     &core.Style{Background: theme.ColorActive},
									},
									Children: []core.Node{
										core.Text{
											ContentFunc: func() string { return locales.SettingsAutoAway(cx) },
											Style: core.Style{
												FlexGrow:   1,
												FlexShrink: core.Shrink(1),
												FontSize:   kit.Pt(cx, 13.5),
												FontWeight: core.FontWeightMedium,
												Color:      theme.ColorText,
											},
										},
										core.Text{
											ContentFunc: func() string { return choiceLabel(s.app.autoAwayMinutes.Get()) },
											MaxLines:    1,
											Style:       core.Style{FontSize: kit.Pt(cx, 13.5), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
										},
										core.Icon{
											SVG:   lucide.ChevronDown(),
											Style: core.Style{FontSize: kit.Pt(cx, 15), Color: theme.ColorTextSecondary, FlexShrink: core.NoShrink},
										},
									},
								}
								return core.Group{
									core.View{
										Style: core.Style{Height: core.Pt(1), Background: theme.ColorHairline},
									},
									s.app.lockable(cx, "presence.auto_away_minutes", func() string { return locales.SettingsAutoAway(cx) },
										func() string { return choiceLabel(s.app.autoAwayMinutes.Get()) },
										s.app.adwDropdownMenu(
											core.Style{Width: core.Pct(100)},
											core.AlignEnd,
											func() string { return locales.SettingsAutoAway(cx) },
											"settings-auto-away-select",
											trigger,
											items...,
										),
									),
								}
							},
						},
					},
				},
			),
		},
	}
}
