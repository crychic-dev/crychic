// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package timezone is the row that searches for and sets the profile's time zone.
package timezone

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const (
	timeZoneMenuMaxWidth       core.Points = 360
	timeZoneMenuMinWidth       core.Points = 240
	timeZoneBrowseListHeight   core.Points = 248
	timeZoneSearchMaxHeight    core.Points = 280
	timeZoneCompactRowCutWidth core.Points = 460
)

// StatusWidth fits the widest 12-hour preview, "12:30 PM (UTC+12:45)",
// so that the input beside it keeps its width.
const StatusWidth = 140

// Field is what the user is typing and how saving it goes. The page that shows
// the row owns it.
type Field struct {
	Input  *core.Signal[string]
	Saving *core.Signal[bool]
	Err    *core.Signal[string]
	// MenuReopen opens the suggestions again when it changes.
	MenuReopen *core.Signal[uint64]
	// Dirty says the user changed Input since it was last saved.
	Dirty bool
}

func NewField(cx *core.Scope) *Field {
	return &Field{
		Input:      core.NewSignal(cx, ""),
		Saving:     core.NewSignal(cx, false),
		Err:        core.NewSignal(cx, ""),
		MenuReopen: core.NewSignal(cx, uint64(0)),
	}
}

// Host is what the row needs from the page that shows it.
type Host struct {
	Now func() time.Time
	// SystemZone is the time zone of this device, "" when unknown.
	SystemZone string
	// Saved returns the time zone in the profile and subscribes the caller to it.
	Saved func() string
	Save  func(zone string)
	// UseSystem fills in and saves SystemZone.
	UseSystem func()
}

type tzMenuModel struct {
	open       bool
	browseMode bool
	options    []mxmodel.TimeZoneOption
	emptyNote  mxmodel.TimeZoneNote
}

func timeZoneRegionLabel(cx *core.Scope, region mxmodel.TimeZoneRegion) string {
	switch region {
	case mxmodel.TimeZoneRegionPopular:
		return locales.SettingsTimeZoneRegionPopular(cx)
	case mxmodel.TimeZoneRegionAll:
		return locales.SettingsTimeZoneRegionAll(cx)
	case mxmodel.TimeZoneRegionAsia:
		return locales.SettingsTimeZoneRegionAsia(cx)
	case mxmodel.TimeZoneRegionEurope:
		return locales.SettingsTimeZoneRegionEurope(cx)
	case mxmodel.TimeZoneRegionAmerica:
		return locales.SettingsTimeZoneRegionAmerica(cx)
	case mxmodel.TimeZoneRegionPacific:
		return locales.SettingsTimeZoneRegionPacific(cx)
	case mxmodel.TimeZoneRegionAustralia:
		return locales.SettingsTimeZoneRegionAustralia(cx)
	case mxmodel.TimeZoneRegionAfrica:
		return locales.SettingsTimeZoneRegionAfrica(cx)
	default:
		return locales.SettingsTimeZoneRegionOther(cx)
	}
}

func timeZoneOptionNote(cx *core.Scope, opt mxmodel.TimeZoneOption) string {
	switch opt.Note {
	case mxmodel.TimeZoneNoteMatchedAlias:
		if opt.MatchedAlias == "" {
			return ""
		}
		return locales.SettingsTimeZoneNoteMatched(cx, opt.MatchedAlias)
	case mxmodel.TimeZoneNoteLegacyLink:
		if opt.MatchedAlias == "" {
			return ""
		}
		return locales.SettingsTimeZoneNoteLegacy(cx, opt.MatchedAlias)
	case mxmodel.TimeZoneNoteBeijing:
		return locales.SettingsTimeZoneNoteBeijing(cx)
	case mxmodel.TimeZoneNoteSanFrancisco:
		return locales.SettingsTimeZoneNoteSanFrancisco(cx)
	case mxmodel.TimeZoneNoteKansai:
		return locales.SettingsTimeZoneNoteKansai(cx)
	case mxmodel.TimeZoneNoteWashingtonDC:
		return locales.SettingsTimeZoneNoteWashingtonDC(cx)
	case mxmodel.TimeZoneNoteUrumqi:
		return locales.SettingsTimeZoneNoteUrumqi(cx)
	case mxmodel.TimeZoneNoteEtcGMTSign:
		return locales.SettingsTimeZoneNoteEtcGMTSign(cx, opt.MatchedAlias, opt.NoteOffset)
	case mxmodel.TimeZoneNoteISS:
		return locales.SettingsTimeZoneNoteISS(cx)
	case mxmodel.TimeZoneNoteMoon:
		return locales.SettingsTimeZoneNoteMoon(cx)
	case mxmodel.TimeZoneNoteNullIsland:
		return locales.SettingsTimeZoneNoteNullIsland(cx)
	case mxmodel.TimeZoneNoteEarliestNewYear:
		return locales.SettingsTimeZoneNoteEarliestNewYear(cx)
	case mxmodel.TimeZoneNoteCrychic:
		return locales.SettingsTimeZoneNoteCrychic(cx)
	default:
		return ""
	}
}

func timeZoneEmptyNoteText(cx *core.Scope, note mxmodel.TimeZoneNote) string {
	if note == mxmodel.TimeZoneNoteMars {
		return locales.SettingsTimeZoneNoteMars(cx)
	}
	return ""
}

// timeZoneSharedBannerNote lifts a note shared verbatim by every search option
// (such as the POSIX Etc/GMT sign warning) into a single header above the list
// so each row stays concise without repeating the same explanation.
func timeZoneSharedBannerNote(cx *core.Scope, opts []mxmodel.TimeZoneOption) string {
	if len(opts) < 2 {
		return ""
	}
	first := timeZoneOptionNote(cx, opts[0])
	if first == "" {
		return ""
	}
	for _, opt := range opts[1:] {
		if timeZoneOptionNote(cx, opt) != first {
			return ""
		}
	}
	return first
}

func buildBrowseTimeZones(now time.Time, region mxmodel.TimeZoneRegion, sysTZ string) []mxmodel.TimeZoneOption {
	base := mxmodel.ListTimeZones(now, region)
	if sysTZ == "" || (region != mxmodel.TimeZoneRegionPopular && region != mxmodel.TimeZoneRegionAll) {
		return base
	}
	sysOpt, ok := mxmodel.TimeZoneOptionFor(sysTZ, now)
	if !ok {
		return base
	}
	out := make([]mxmodel.TimeZoneOption, 0, len(base)+1)
	out = append(out, sysOpt)
	for _, opt := range base {
		if opt.Name == sysTZ {
			continue
		}
		out = append(out, opt)
	}
	return out
}

// Row shows field with its suggestions and actions.
func Row(cx *core.Scope, field *Field, host Host) core.Node {
	rowRef := new(core.Ref)
	inputRef := new(core.Ref)
	listRef := new(core.Ref)
	sysTZ := host.SystemZone
	placeholder := func() string {
		if sysTZ != "" {
			return sysTZ
		}
		return "Europe/London"
	}

	tzFocused := core.NewSignal(cx, false)
	tzMenuPinned := core.NewSignal(cx, false)
	tzBrowseAll := core.NewSignal(cx, false)
	tzDismissed := core.NewSignal(cx, false)
	tzComposing := core.NewSignal(cx, false)
	tzRegion := core.NewSignal(cx, mxmodel.TimeZoneRegionPopular)
	tzHighlight := core.NewSignal(cx, 0)

	closeTZMenu := func() {
		tzDismissed.Set(true)
		tzMenuPinned.Set(false)
		tzBrowseAll.Set(false)
	}

	lastReopen := field.MenuReopen.GetUntracked()
	cx.Effect(func() {
		rev := field.MenuReopen.Get()
		if rev == lastReopen {
			return
		}
		lastReopen = rev
		cx.Untrack(func() {
			tzDismissed.Set(false)
			tzBrowseAll.Set(false)
			tzMenuPinned.Set(true)
			inputRef.Focus()
		})
	})

	tzModel := core.NewMemoFunc(cx, func() tzMenuModel {
		if (!tzFocused.Get() && !tzMenuPinned.Get()) || tzDismissed.Get() {
			return tzMenuModel{}
		}
		q := strings.TrimSpace(field.Input.Get())
		now := host.Now()
		if q == "" || tzBrowseAll.Get() {
			return tzMenuModel{
				open:       true,
				browseMode: true,
				options:    buildBrowseTimeZones(now, tzRegion.Get(), sysTZ),
			}
		}
		res := mxmodel.SearchTimeZonesRich(q, now, 24)
		if len(res.Options) == 0 {
			if res.EmptyNote != mxmodel.TimeZoneNoteNone {
				return tzMenuModel{open: true, emptyNote: res.EmptyNote}
			}
			return tzMenuModel{}
		}
		if !tzMenuPinned.Get() && res.Options[0].Name == q && res.Options[0].Note == mxmodel.TimeZoneNoteNone {
			return tzMenuModel{}
		}
		return tzMenuModel{
			open:       true,
			browseMode: false,
			options:    res.Options,
		}
	}, nil)

	tzMenuShown := func() bool { return tzModel.Get().open }

	cx.Effect(func() {
		m := tzModel.Get()
		cx.Untrack(func() {
			nextIdx := 0
			if m.browseMode {
				cur := strings.TrimSpace(field.Input.GetUntracked())
				if cur != "" {
					for i, opt := range m.options {
						if opt.Name == cur {
							nextIdx = i
							break
						}
					}
				}
			}
			tzHighlight.Set(nextIdx)
			if m.browseMode && len(m.options) > 0 {
				listRef.RevealIndex(nextIdx, false)
			}
		})
	})

	stepTZHighlight := func(delta int) {
		m := tzModel.GetUntracked()
		if len(m.options) == 0 {
			return
		}
		next := (tzHighlight.GetUntracked() + delta) % len(m.options)
		if next < 0 {
			next += len(m.options)
		}
		tzHighlight.Set(next)
		if m.browseMode {
			listRef.RevealIndex(next, false)
		}
	}

	acceptTZAt := func(idx int) {
		opts := tzModel.GetUntracked().options
		if idx < 0 || idx >= len(opts) {
			return
		}
		field.Dirty = true
		field.Err.Set("")
		field.Input.Set(opts[idx].Name)
		closeTZMenu()
		inputRef.Focus()
	}

	toggleTZMenu := func() {
		if tzModel.GetUntracked().open {
			closeTZMenu()
			return
		}
		tzDismissed.Set(false)
		tzBrowseAll.Set(true)
		tzMenuPinned.Set(true)
		inputRef.Focus()
	}

	tzKeys := core.Show{
		When: func() bool { return tzMenuShown() && !tzComposing.Get() },
		Then: func(keyCx *core.Scope) core.Node {
			keyCx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, closeTZMenu)
			return core.Show{
				When: func() bool { return len(tzModel.Get().options) > 0 },
				Then: func(navCx *core.Scope) core.Node {
					navCx.OnKeyWith("tab", core.KeyOptions{When: core.KeyAlways, Repeat: true}, func() { stepTZHighlight(1) })
					navCx.OnKeyWith("shift+tab", core.KeyOptions{When: core.KeyAlways, Repeat: true}, func() { stepTZHighlight(-1) })
					navCx.OnKeyWith("down", core.KeyOptions{When: core.KeyAlways, Repeat: true}, func() { stepTZHighlight(1) })
					navCx.OnKeyWith("up", core.KeyOptions{When: core.KeyAlways, Repeat: true}, func() { stepTZHighlight(-1) })
					navCx.OnKeyWith("enter", core.KeyOptions{When: core.KeyAlways}, func() { acceptTZAt(tzHighlight.GetUntracked()) })
					return nil
				},
			}
		},
	}

	renderOptionRow := func(itemCx *core.Scope, itemFn func() mxmodel.TimeZoneOption, idxFn func() int, browse bool, reveal bool, hideNote func() bool) core.Node {
		var optRef core.Ref
		if reveal {
			itemCx.Effect(func() {
				if tzHighlight.Get() == idxFn() {
					optRef.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
				}
			})
		}
		desktop := !core.Untracked(itemCx, func() bool { return kit.TouchInput(itemCx) })
		downed := false
		return core.View{
			Ref:       &optRef,
			LabelFunc: func() string { return itemFn().Name },
			Role:      core.RoleOption,
			NoFocus:   true,
			OnPressDown: func(core.PressEvent) {
				if desktop {
					downed = true
					acceptTZAt(idxFn())
				}
			},
			OnPress: func(core.PressEvent) {
				if !downed {
					acceptTZAt(idxFn())
				}
				downed = false
			},
			StyleFunc: func() core.Style {
				bg := core.Transparent
				if tzHighlight.Get() == idxFn() {
					bg = theme.ColorActive
				}
				return core.Style{
					Direction:    core.Column,
					Gap:          kit.Pt(itemCx, 2),
					Padding:      kit.EdgesXY(kit.Pt(itemCx, 10), kit.Pt(itemCx, 6)),
					CornerRadius: kit.Pt(itemCx, 7),
					Background:   bg,
					Cursor:       core.CursorPointer,
					Hover:        &core.Style{Background: theme.ColorHover},
				}
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Direction:      core.Row,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifySpaceBetween,
						Gap:            kit.Pt(itemCx, 10),
					},
					Children: []core.Node{
						core.View{
							Style: core.Style{
								Direction:  core.Row,
								AlignItems: core.AlignCenter,
								Gap:        kit.Pt(itemCx, 6),
								FlexGrow:   1,
								FlexShrink: core.Shrink(1),
								MinWidth:   core.Pt(0),
							},
							Children: []core.Node{
								core.Show{
									When: func() bool {
										return browse && sysTZ != "" && idxFn() == 0 && itemFn().Name == sysTZ &&
											(tzRegion.Get() == mxmodel.TimeZoneRegionPopular || tzRegion.Get() == mxmodel.TimeZoneRegionAll)
									},
									Then: func(*core.Scope) core.Node {
										return core.Icon{
											SVG: lucide.LocateFixed(),
											Style: core.Style{
												FontSize:   kit.Pt(itemCx, 12),
												Color:      theme.ColorTextMuted,
												FlexShrink: core.NoShrink,
											},
										}
									},
								},
								core.Text{
									ContentFunc:   func() string { return itemFn().Name },
									MaxLines:      1,
									EllipsizeMode: core.EllipsizeTail,
									Style: core.Style{
										FontSize:   kit.Pt(itemCx, 13),
										FontWeight: core.FontWeightMedium,
										Color:      theme.ColorText,
										FlexShrink: core.Shrink(1),
										MinWidth:   core.Pt(0),
									},
								},
							},
						},
						core.View{
							Style: core.Style{
								Direction:  core.Row,
								AlignItems: core.AlignCenter,
								Gap:        kit.Pt(itemCx, 6),
								FlexShrink: core.NoShrink,
							},
							Children: []core.Node{
								core.Text{
									ContentFunc: func() string { return itemFn().Offset },
									MaxLines:    1,
									Style: core.Style{
										FontSize:   kit.Pt(itemCx, 12),
										Color:      theme.ColorTextMuted,
										FlexShrink: core.NoShrink,
									},
								},
								core.Show{
									When: func() bool {
										cur := strings.TrimSpace(field.Input.Get())
										return browse && cur != "" && itemFn().Name == cur
									},
									Then: func(*core.Scope) core.Node {
										return core.Icon{
											SVG: lucide.Check(),
											Style: core.Style{
												FontSize:   kit.Pt(itemCx, 13),
												Color:      theme.ColorAccent,
												FlexShrink: core.NoShrink,
											},
										}
									},
								},
							},
						},
					},
				},
				core.Show{
					When: func() bool {
						if browse || (hideNote != nil && hideNote()) {
							return false
						}
						return timeZoneOptionNote(itemCx, itemFn()) != ""
					},
					Then: func(noteCx *core.Scope) core.Node {
						return core.Text{
							ContentFunc: func() string { return timeZoneOptionNote(noteCx, itemFn()) },
							MaxLines:    2,
							Style: core.Style{
								FontSize:   kit.Pt(noteCx, 11.5),
								LineHeight: kit.Pt(noteCx, 16),
								Color:      theme.ColorTextMuted,
							},
						}
					},
				},
			},
		}
	}

	tzPopup := core.Show{
		When: tzMenuShown,
		Then: func(popCx *core.Scope) core.Node {
			regions := mxmodel.TimeZoneRegions()
			regionTabs := make([]core.Node, 0, len(regions))
			for _, region := range regions {
				r := region
				tabDesktop := !core.Untracked(popCx, func() bool { return kit.TouchInput(popCx) })
				tabDowned := false
				selectRegion := func() {
					tzRegion.Set(r)
					tzHighlight.Set(0)
					listRef.ScrollToIndex(0, false)
				}
				regionTabs = append(regionTabs, core.View{
					TestID:    "settings-timezone-region-" + string(r),
					Role:      core.RoleTab,
					LabelFunc: func() string { return timeZoneRegionLabel(popCx, r) },
					Selected:  func() bool { return tzRegion.Get() == r },
					NoFocus:   true,
					OnPressDown: func(core.PressEvent) {
						if tabDesktop {
							tabDowned = true
							selectRegion()
						}
					},
					OnPress: func(core.PressEvent) {
						if !tabDowned {
							selectRegion()
						}
						tabDowned = false
					},
					Style: core.Style{
						Padding:      kit.EdgesXY(kit.Pt(popCx, 8), kit.Pt(popCx, 4)),
						CornerRadius: kit.Pt(popCx, 6),
						Background:   core.Transparent,
						Cursor:       core.CursorPointer,
						Hover:        &core.Style{Background: theme.ColorHover},
						Selected:     &core.Style{Background: theme.ColorActive},
					},
					Children: []core.Node{
						core.Text{
							ContentFunc: func() string { return timeZoneRegionLabel(popCx, r) },
							MaxLines:    1,
							StyleFunc: func() core.Style {
								c := theme.ColorTextMuted
								w := core.FontWeightNormal
								if tzRegion.Get() == r {
									c = theme.ColorText
									w = core.FontWeightMedium
								}
								return core.Style{
									FontSize:   kit.Pt(popCx, 11.5),
									FontWeight: w,
									Color:      c,
								}
							},
						},
					},
				})
			}

			return core.Overlay{
				Anchor:     rowRef,
				Placement:  core.PlaceBottom,
				Align:      core.AlignStart,
				Offset:     kit.Pt(popCx, 4),
				Margin:     kit.Pt(popCx, 8),
				HoldToRoom: true,
				OnPosition: func(p core.OverlayPosition) {
					if p.AnchorHidden {
						closeTZMenu()
					}
				},
				OnPressOutside: func(core.Point) { closeTZMenu() },
				OnCancel:       closeTZMenu,
				TestID:         "settings-timezone-suggest",
				Role:           core.RoleListbox,
				StyleFunc: func() core.Style {
					w := kit.Pt(popCx, timeZoneMenuMaxWidth)
					if winW := popCx.Env().Window().Width; winW > 0 {
						avail := winW - kit.Pt(popCx, 24)
						if avail < w {
							w = max(kit.Pt(popCx, timeZoneMenuMinWidth), avail)
						}
					}
					return core.Style{
						Width:        core.Pt(w),
						Padding:      core.All(kit.Pt(popCx, 5)),
						Gap:          kit.Pt(popCx, 4),
						CornerRadius: kit.Pt(popCx, 10),
						Background:   theme.ColorPopover,
						BorderWidth:  1,
						BorderColor:  theme.ColorBorder,
						Overflow:     core.Hidden,
						Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(popCx, 6)}, Blur: kit.Pt(popCx, 18), Color: theme.ColorShadow}},
						Transition:   kit.TransitionSuggest(),
					}
				},
				Children: []core.Node{
					core.Show{
						When: func() bool { return tzModel.Get().browseMode },
						Then: func(*core.Scope) core.Node {
							return core.View{
								Style: core.Style{Gap: kit.Pt(popCx, 4)},
								Children: []core.Node{
									core.View{
										TestID: "settings-timezone-regions",
										Role:   core.RoleTabList,
										Style: core.Style{
											Direction: core.Row,
											Wrap:      core.Wrap,
											Gap:       kit.Pt(popCx, 2),
											Padding:   kit.EdgesXY(kit.Pt(popCx, 4), kit.Pt(popCx, 2)),
										},
										Children: regionTabs,
									},
									core.View{
										Style: core.Style{Height: core.Pt(1), Background: theme.ColorHairline},
									},
									core.List{
										Ref:           listRef,
										TestID:        "settings-timezone-browse-list",
										EstimatedSize: kit.Pt(popCx, 32),
										Behavior:      core.ScrollBehavior{KeyboardShouldPersistTaps: core.KeyboardTapsHandled},
										Style:         core.Style{Height: core.Pt(kit.Pt(popCx, timeZoneBrowseListHeight))},
										Count:         func() int { return len(tzModel.Get().options) },
										Key: func(i int) any {
											opts := tzModel.GetUntracked().options
											if i >= 0 && i < len(opts) {
												return opts[i].Name
											}
											return i
										},
										Row: func(rowCx *core.Scope, row core.ListRow) core.Node {
											itemFn := func() mxmodel.TimeZoneOption {
												opts := tzModel.Get().options
												idx := row.Index()
												if idx >= 0 && idx < len(opts) {
													return opts[idx]
												}
												return mxmodel.TimeZoneOption{}
											}
											return renderOptionRow(rowCx, itemFn, row.Index, true, false, nil)
										},
									},
								},
							}
						},
						Else: func(searchCx *core.Scope) core.Node {
							sharedBanner := func() string { return timeZoneSharedBannerNote(searchCx, tzModel.Get().options) }
							hasBanner := func() bool { return sharedBanner() != "" }
							return core.Show{
								When: func() bool { return len(tzModel.Get().options) > 0 },
								Then: func(*core.Scope) core.Node {
									return core.View{
										Style: core.Style{Gap: kit.Pt(searchCx, 4)},
										Children: []core.Node{
											core.Show{
												When: hasBanner,
												Then: func(*core.Scope) core.Node {
													return core.View{
														Style: core.Style{Gap: kit.Pt(searchCx, 4)},
														Children: []core.Node{
															core.Text{
																TestID:      "settings-timezone-banner-note",
																ContentFunc: sharedBanner,
																Style: core.Style{
																	Padding:    kit.EdgesXY(kit.Pt(searchCx, 10), kit.Pt(searchCx, 4)),
																	FontSize:   kit.Pt(searchCx, 11.5),
																	LineHeight: kit.Pt(searchCx, 16),
																	Color:      theme.ColorTextMuted,
																},
															},
															core.View{
																Style: core.Style{Height: core.Pt(1), Background: theme.ColorHairline},
															},
														},
													}
												},
											},
											core.Scroll{
												Style:    core.Style{MaxHeight: core.Pt(kit.Pt(searchCx, timeZoneSearchMaxHeight))},
												Behavior: core.ScrollBehavior{KeyboardShouldPersistTaps: core.KeyboardTapsHandled},
												Children: []core.Node{
													core.Each(
														func() []mxmodel.TimeZoneOption { return tzModel.Get().options },
														func(it mxmodel.TimeZoneOption) string { return it.Name },
														func(itemCx *core.Scope, itemFn func() mxmodel.TimeZoneOption, idxFn func() int) core.Node {
															return renderOptionRow(itemCx, itemFn, idxFn, false, true, hasBanner)
														},
													),
												},
											},
										},
									}
								},
								Else: func(emptyCx *core.Scope) core.Node {
									return core.View{
										TestID: "settings-timezone-empty-note",
										Style:  core.Style{Padding: kit.EdgesXY(kit.Pt(emptyCx, 10), kit.Pt(emptyCx, 8))},
										Children: []core.Node{
											core.Text{
												ContentFunc: func() string { return timeZoneEmptyNoteText(emptyCx, tzModel.Get().emptyNote) },
												Style: core.Style{
													FontSize:   kit.Pt(emptyCx, 12.5),
													LineHeight: kit.Pt(emptyCx, 18),
													Color:      theme.ColorTextMuted,
												},
											},
										},
									}
								},
							}
						},
					},
				},
			}
		},
	}

	toggleBtn := kit.IconButton(
		cx,
		lucide.ChevronDown,
		func() string { return locales.SettingsTimeZoneBrowse(cx) },
		tzMenuShown,
		toggleTZMenu,
	)
	toggleBtn.TestID = "settings-timezone-menu-toggle"
	toggleBtn.NoFocus = true

	return core.View{
		Ref:     rowRef,
		NoFocus: true,
		OnPress: func(core.PressEvent) { inputRef.Focus() },
		Style: core.Style{
			Padding: core.Edges{Left: kit.Pt(cx, 14), Right: kit.Pt(cx, 10), Top: kit.Pt(cx, 8), Bottom: kit.Pt(cx, 8)},
			Hover:   &core.Style{Background: theme.ColorHover},
		},
		Children: []core.Node{
			tzKeys,
			tzPopup,
			core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        kit.Pt(cx, 8),
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: kit.Pt(cx, 2)},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return locales.SettingsTimeZone(cx) },
								Style: core.Style{
									FontSize:   kit.Pt(cx, 11.5),
									FontWeight: core.FontWeightMedium,
									Color:      theme.ColorTextMuted,
								},
							},
							kit.TextInputMenu(cx, kit.TextInputMenuOptions{
								Ref: inputRef,
							}, core.Input{
								Ref:             inputRef,
								TestID:          "settings-timezone-input",
								Value:           field.Input.Get,
								PlaceholderFunc: placeholder,
								OnFocus: func() {
									tzFocused.Set(true)
									tzDismissed.Set(false)
								},
								OnBlur: func() {
									tzFocused.Set(false)
									tzMenuPinned.Set(false)
									tzBrowseAll.Set(false)
								},
								OnCompositionChange: func(c core.Composition) {
									tzComposing.Set(c.Composing)
								},
								OnChange: func(v string) {
									field.Dirty = true
									field.Err.Set("")
									tzDismissed.Set(false)
									tzMenuPinned.Set(false)
									tzBrowseAll.Set(false)
									field.Input.Set(v)
								},
								OnSubmit: func(string) { host.Save(field.Input.Get()) },
								Style: core.Style{
									Height:   core.Pt(kit.Pt(cx, 24)),
									FontSize: kit.Pt(cx, 14),
									Color:    theme.ColorText,
								},
							}),
						},
					},
					core.View{
						TestID: "settings-timezone-status",
						Style: core.Style{
							Direction:      core.Row,
							JustifyContent: core.JustifyEnd,
							Width:          core.Pt(kit.Pt(cx, StatusWidth)),
							FlexShrink:     core.NoShrink,
						},
						Children: []core.Node{
							core.Show{
								When: func() bool { return field.Err.Get() != "" },
								Then: func(cx *core.Scope) core.Node {
									return core.View{
										Tooltip: kit.Tooltip(field.Err.Get),
										Style:   core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
										Children: []core.Node{
											core.Text{
												TestID:      "settings-timezone-error",
												ContentFunc: field.Err.Get,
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
								Else: func(cx *core.Scope) core.Node {
									return core.Show{
										When: func() bool {
											_, ok := mxmodel.ParseTimeZone(strings.TrimSpace(field.Input.Get()))
											return ok
										},
										Then: func(cx *core.Scope) core.Node {
											return core.Text{
												TestID: "settings-timezone-preview",
												ContentFunc: func() string {
													loc, ok := mxmodel.ParseTimeZone(strings.TrimSpace(field.Input.Get()))
													if !ok {
														return ""
													}
													nowInLoc := host.Now().In(loc)
													_, offsetSec := nowInLoc.Zone()
													return locales.SettingsTimeZonePreview(
														cx,
														locales.TimeShort(cx, nowInLoc),
														mxmodel.FormatUTCOffset(offsetSec),
													)
												},
												MaxLines: 1,
												Style: core.Style{
													FontSize:   kit.Pt(cx, 11.5),
													Color:      theme.ColorTextMuted,
													FlexShrink: core.Shrink(1),
													MinWidth:   core.Pt(0),
												},
											}
										},
									}
								},
							},
						},
					},
					core.Show{
						When: field.Saving.Get,
						Then: func(cx *core.Scope) core.Node {
							return kit.RowTrailingIcon(cx, nsui.Spinner{Size: kit.Pt(cx, 15), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return kit.Roles(cx).Accent }})
						},
						Else: func(cx *core.Scope) core.Node {
							return core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 2), FlexShrink: core.NoShrink},
								Children: []core.Node{
									core.Show{
										When: func() bool {
											if sysTZ == "" || strings.TrimSpace(field.Input.Get()) == sysTZ {
												return false
											}
											if winW := cx.Env().Window().Width; winW > 0 && winW < kit.Pt(cx, timeZoneCompactRowCutWidth) {
												return false
											}
											return true
										},
										Then: func(cx *core.Scope) core.Node {
											return kit.IconButton(
												cx,
												lucide.LocateFixed,
												func() string { return locales.SettingsUseSystemTimeZoneNamed(cx, sysTZ) },
												nil,
												host.UseSystem,
											)
										},
									},
									core.Show{
										When: func() bool { return strings.TrimSpace(field.Input.Get()) != host.Saved() },
										Then: func(cx *core.Scope) core.Node {
											return kit.IconButton(
												cx,
												lucide.Check,
												func() string { return locales.SettingsSaveTimeZone(cx) },
												nil,
												func() { host.Save(field.Input.Get()) },
											)
										},
									},
									core.Show{
										When: func() bool { return host.Saved() != "" },
										Then: func(cx *core.Scope) core.Node {
											return kit.IconButton(
												cx,
												lucide.X,
												func() string { return locales.SettingsClearTimeZone(cx) },
												nil,
												func() { host.Save("") },
											)
										},
									},
									toggleBtn,
								},
							}
						},
					},
				},
			},
		},
	}
}
