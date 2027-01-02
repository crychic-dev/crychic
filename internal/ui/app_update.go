// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/base/textview/highlight"
	"github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"

	"crychic"
	"crychic/assets"
	"crychic/internal/config"
	"crychic/internal/locales"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

const (
	// The first check waits for startup to settle.
	updateFirstCheck    = 30 * time.Second
	updateCheckInterval = 24 * time.Hour
)

// updateState is what Crychic shows of its own updates, which it checks for
// itself rather than through NSGo's alerts.
type updateState struct {
	// offer is the newer release the last check found, nil for none.
	offer *core.Signal[*updater.Update]
	phase *core.Memo[updater.Phase]
	// checking is a check in flight; upToDate says the last manual one found nothing.
	checking, upToDate *core.Signal[bool]
	autoCheck          *core.Memo[bool]
	// detailOpen shows the offer's details, with its notes.
	detailOpen, notesExpanded *core.Signal[bool]
	notesLoading              *core.Signal[bool]
	notesMarkdown             *core.Signal[string]
	notesOffer                *updater.Update
}

func (a *App) initUpdates(cx *core.Scope) {
	a.update = updateState{
		offer:         core.NewSignal[*updater.Update](cx, nil),
		phase:         core.NewMemo(cx, func() updater.Phase { return updater.Status(cx).Phase }),
		checking:      core.NewSignal(cx, false),
		upToDate:      core.NewSignal(cx, false),
		autoCheck:     prefMemo(cx, a, func(p config.Preferences) bool { return !p.NoUpdateChecks }),
		detailOpen:    core.NewSignal(cx, false),
		notesExpanded: core.NewSignal(cx, false),
		notesLoading:  core.NewSignal(cx, false),
		notesMarkdown: core.NewSignal(cx, ""),
	}
	if !a.updatesSelf(cx) {
		return
	}
	timer := kit.NewScopeTimer(cx)
	var scheduled func()
	scheduled = func() {
		if a.update.autoCheck.GetUntracked() {
			a.checkForUpdate(cx, true)
		}
		timer.After(updateCheckInterval, scheduled)
	}
	timer.After(updateFirstCheck, scheduled)
}

// updatesSelf reports whether this copy updates itself from its channel's feed.
func (a *App) updatesSelf(cx *core.Scope) bool {
	return crychic.Channel != "" && updater.Status(cx).Capability.Channels
}

func (a *App) setUpdateAutoCheck(on bool) {
	a.savePrefs(func(p *config.Preferences) { p.NoUpdateChecks = !on })
}

func (a *App) setUpdateChannel(cx *core.Scope, channel string) {
	if updater.Status(cx).Channel == channel {
		return
	}
	updater.SetChannel(cx, channel)
	a.update.offer.Set(nil)
	a.update.upToDate.Set(false)
	a.update.notesOffer = nil
	a.update.notesLoading.Set(false)
	a.update.notesMarkdown.Set("")
}

// checkForUpdate finds a newer release; a manual check also says when there is none or it failed.
func (a *App) checkForUpdate(cx *core.Scope, background bool) {
	if a.update.checking.GetUntracked() {
		return
	}
	// A scheduled check must not replace the release being read or installed.
	if background && (a.update.detailOpen.GetUntracked() || a.update.phase.GetUntracked() != updater.PhaseIdle) {
		return
	}
	a.update.checking.Set(true)
	a.update.upToDate.Set(false)
	updater.Find(a.appScope(), background, func(u updater.Update) {
		a.update.checking.Set(false)
		switch {
		case u.Found():
			a.update.offer.Set(&u)
			if !background {
				a.openUpdateDetails()
			}
		case background:
		case u.Err != nil:
			a.showToast(locales.UpdateCheckFailed(cx))
		default:
			a.update.offer.Set(nil)
			a.update.upToDate.Set(true)
		}
	})
}

// updateListed reports whether the downloads list shows the update.
func (a *App) updateListed() bool {
	return a.update.offer.Get() != nil || a.update.phase.Get() != updater.PhaseIdle
}

func (a *App) updateProgress(cx *core.Scope) float32 {
	return float32(updater.Status(cx).Fraction() * 100)
}

func updateProgressText(cx *core.Scope, st updater.State) string {
	if st.Total <= 0 {
		return format.ByteSize(st.Loaded)
	}
	if st.Loaded <= 0 {
		return format.ByteSize(st.Total)
	}
	return locales.DlProgress(cx, format.ByteSize(st.Loaded), format.ByteSize(st.Total), fmt.Sprintf("%.0f", st.Fraction()*100))
}

func (a *App) updateProgressRing(cx *core.Scope) core.Node {
	return nsui.ProgressRing{
		Value:         func() float32 { return a.updateProgress(cx) },
		Indeterminate: func() bool { return updater.Status(cx).Total <= 0 },
		Size:          kit.Pt(cx, 18),
		LineWidth:     kit.Pt(cx, 2.2),
		Tint:          func() core.Color { return a.roles().Accent },
	}
}

func (a *App) downloadUpdate() {
	u := a.update.offer.GetUntracked()
	if u == nil {
		return
	}
	if u.Size > 0 {
		a.download(a.appScope(), *u, true)
	} else if u.Page != "" {
		a.update.detailOpen.Set(false)
		a.rootCx.OpenURL(u.Page, nil)
	}
}

// download downloads u. When findAgain, a package gone from every source, as a
// newer build replaced it in the feed, has the newer build offered and downloaded.
func (a *App) download(cx *core.Scope, u updater.Update, findAgain bool) {
	updater.Download(cx, u, func(err error) {
		switch {
		case findAgain && errors.Is(err, updater.ErrGone):
			updater.Find(cx, false, func(newer updater.Update) {
				if !newer.Found() || newer.Version == u.Version {
					a.showToast(locales.UpdateDownloadFailed(cx))
					return
				}
				a.update.offer.Set(&newer)
				if a.update.detailOpen.GetUntracked() {
					a.loadUpdateNotes(cx, &newer)
				}
				a.download(cx, newer, false)
			})
		case err != nil:
			a.showToast(locales.UpdateDownloadFailed(cx))
		case !a.update.detailOpen.GetUntracked():
			a.showToast(locales.UpdateReadyTitle(cx))
		}
	})
}

// updateVersion returns the offered or staged release version, or "" if unknown.
func (a *App) updateVersion(cx *core.Scope) string {
	if u := a.update.offer.Get(); u != nil && u.Version != "" {
		return u.Version
	}
	return updater.Status(cx).Available.Version
}

// updateRow is the update's entry at the top of the downloads list.
func (a *App) updateRow(cx *core.Scope) core.Node {
	title := func() string {
		if v := a.updateVersion(cx); v != "" {
			return v
		}
		if a.update.phase.Get() == updater.PhaseReady {
			return locales.UpdateReadyTitle(cx)
		}
		return locales.UpdateDetailsTitle(cx)
	}
	subtitle := func() string {
		st := updater.Status(cx)
		switch st.Phase {
		case updater.PhaseDownloading:
			if st.Total <= 0 {
				return locales.AttachDownloading(cx)
			}
			return updateProgressText(cx, st)
		case updater.PhaseInstalling:
			return locales.UpdateInstalling(cx)
		case updater.PhaseReady:
			return locales.UpdateReadyRow(cx)
		}
		if u := a.update.offer.Get(); u != nil && u.Size > 0 {
			return locales.UpdateRowAvailable(cx, format.ByteSize(u.Size))
		}
		return locales.UpdateDetailsTitle(cx)
	}
	return kit.WithTestID(core.View{
		OnPress: func(core.PressEvent) { a.openUpdateDetails() },
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 10),
			Padding: kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 10)), CornerRadius: kit.Pt(cx, 10),
			Background: theme.ColorCard, Cursor: core.CursorPointer, Hover: &core.Style{Background: theme.ColorHover},
		},
		Children: []core.Node{
			core.SVGView{
				SVG:   assets.AppLogo(),
				Style: core.Style{Width: core.Pt(kit.Pt(cx, 34)), Height: core.Pt(kit.Pt(cx, 34)), FlexShrink: core.NoShrink},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: kit.Pt(cx, 3)},
				Children: []core.Node{
					core.Text{
						ContentFunc:   title,
						MaxLines:      1,
						EllipsizeMode: core.EllipsizeTail,
						Style:         core.Style{FontSize: kit.Pt(cx, 13.5), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
					},
					core.Text{
						ContentFunc:   subtitle,
						MaxLines:      1,
						EllipsizeMode: core.EllipsizeTail,
						Style:         core.Style{FontSize: kit.Pt(cx, 11.5), Color: theme.ColorTextMuted, FontVariant: core.FontTabularNums},
					},
				},
			},
			core.Dynamic(func(cx *core.Scope) core.Node {
				switch a.update.phase.Get() {
				case updater.PhaseDownloading:
					return kit.RowTrailingIcon(cx, a.updateProgressRing(cx))
				case updater.PhaseInstalling:
					return kit.RowTrailingIcon(cx, nsui.Spinner{Size: kit.Pt(cx, 16), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().Accent }})
				case updater.PhaseIdle:
					if u := a.update.offer.Get(); u != nil && (u.Size > 0 || u.Page != "") {
						return kit.CompactButton(cx, func() string { return locales.UpdateDownload(cx) }, kit.ButtonRegular, a.downloadUpdate)
					}
				}
				return kit.ChevronIcon(cx)
			}),
		},
	}, "downloads-update")
}

// updateWaiting reports an update the user has not acted on: found and not downloading, or downloaded and not installed.
func (a *App) updateWaiting() bool {
	switch a.update.phase.Get() {
	case updater.PhaseIdle:
		return a.update.offer.Get() != nil
	case updater.PhaseReady:
		return true
	}
	return false
}

// updateNotesShown is how many note blocks/list items the details show before Show All.
const updateNotesShown = 6

// combineUpdateNotesMarkdown joins per-release Markdown newest first, adding a
// version heading before each section when several releases are included.
func combineUpdateNotesMarkdown(releases []updater.Release, sections []string) string {
	var parts []string
	for i, md := range sections {
		md = strings.TrimSpace(md)
		if md == "" {
			continue
		}
		if len(releases) > 1 && i < len(releases) && releases[i].Version != "" {
			md = "## " + releases[i].Version + "\n\n" + md
		}
		parts = append(parts, md)
	}
	return strings.Join(parts, "\n\n")
}

// truncateNotesDocument caps a parsed release notes document at maxItems
// headings, paragraphs, and list items, dropping any orphan trailing heading.
func truncateNotesDocument(doc textview.Document, maxItems int) (textview.Document, bool) {
	if maxItems <= 0 {
		return doc, false
	}
	var kept []textview.Block
	count := 0
	for i, blk := range doc.Blocks {
		if count >= maxItems {
			return textview.Document{Blocks: kept}, true
		}
		if list, ok := blk.(textview.List); ok {
			rem := maxItems - count
			if len(list.Items) > rem {
				short := list
				short.Items = list.Items[:rem]
				kept = append(kept, short)
				return textview.Document{Blocks: kept}, true
			}
			kept = append(kept, list)
			count += len(list.Items)
			continue
		}
		kept = append(kept, blk)
		count++
		if _, isHeading := blk.(textview.Heading); isHeading && count == maxItems && i+1 < len(doc.Blocks) {
			kept = kept[:len(kept)-1]
			return textview.Document{Blocks: kept}, true
		}
	}
	return doc, false
}

// loadUpdateNotes reads the notes of the releases since the running one, newest first.
func (a *App) loadUpdateNotes(cx *core.Scope, u *updater.Update) {
	if a.update.notesOffer == u {
		return
	}
	a.update.notesOffer = u
	a.update.notesExpanded.Set(false)
	a.update.notesMarkdown.Set("")
	releases := u.Releases
	if len(releases) == 0 {
		a.update.notesLoading.Set(false)
		return
	}
	a.update.notesLoading.Set(true)
	sections := make([]string, len(releases))
	left := len(releases)
	for i, r := range releases {
		updater.LoadNotes(cx, r.Notes, func(markdown string, _ error) {
			sections[i] = markdown
			if left--; left == 0 && a.update.offer.GetUntracked() == u {
				a.update.notesLoading.Set(false)
				a.update.notesMarkdown.Set(combineUpdateNotesMarkdown(releases, sections))
			}
		})
	}
}

func (a *App) openUpdateDetails() {
	if !a.updateListed() {
		return
	}
	a.downloadsOpen.Set(false)
	if u := a.update.offer.GetUntracked(); u != nil {
		a.loadUpdateNotes(a.appScope(), u)
	}
	a.update.detailOpen.Set(true)
}

func (a *App) updateNotesTextViewStyle(part textview.Part) core.Style {
	p := a.roles()
	switch part {
	case textview.PartRoot:
		return core.Style{
			FlexGrow:       1,
			MinWidth:       core.Pt(0),
			FontSize:       a.uiPt(13),
			LineHeight:     a.uiPt(19),
			Color:          p.Text,
			Gap:            a.uiPt(6),
			SelectionColor: p.Selection,
		}
	case textview.PartHeading:
		return core.Style{FontWeight: core.FontWeightBold, Color: p.Text, Margin: core.Edges{Top: a.uiPt(4)}}
	case textview.PartHeading1, textview.PartHeading2:
		return core.Style{FontSize: a.uiPt(13.5), LineHeight: a.uiPt(19), FontWeight: core.FontWeightBold}
	case textview.PartHeading3, textview.PartHeading4, textview.PartHeading5, textview.PartHeading6:
		return core.Style{FontSize: a.uiPt(13), LineHeight: a.uiPt(18), FontWeight: core.FontWeightSemibold, Color: p.TextSecondary}
	case textview.PartList:
		return core.Style{Gap: a.uiPt(4)}
	default:
		return a.messageTextViewStyle(part, nil, 0.93)
	}
}

// Phase changes leave the release notes and their scroll position intact.
func (a *App) updateDetailsDialog(cx *core.Scope, onClosed func()) core.Node {
	closeDialog := func() { a.update.detailOpen.Set(false) }
	offer := func() updater.Update {
		if u := a.update.offer.Get(); u != nil {
			return *u
		}
		return updater.Update{}
	}
	type parsedNotes struct {
		full      textview.Document
		short     textview.Document
		truncated bool
	}
	notesDoc := core.NewMemoFunc(cx, func() parsedNotes {
		md := a.update.notesMarkdown.Get()
		if md == "" {
			return parsedNotes{}
		}
		full := rewriteDocumentLinks(textview.ParseWith(md, textview.Options{NoHTML: true}))
		short, truncated := truncateNotesDocument(full, updateNotesShown)
		return parsedNotes{full: full, short: short, truncated: truncated}
	}, func(a, b parsedNotes) bool { return false })

	metaLine := func() string {
		u := offer()
		parts := []string{locales.UpdateDetailsCurrent(cx, crychic.Version)}
		if u.Size > 0 {
			parts = append(parts, format.ByteSize(u.Size))
		}
		if !u.Published.IsZero() {
			parts = append(parts, locales.DateYearMonthDay(cx, u.Published.Local()))
		}
		return format.CompactList(cx, parts)
	}

	hoveredLink := core.NewSignal(cx, "")
	notesHighlighter := highlight.New(cx)

	return a.adwPopup(cx, kit.PopupSpec{
		Open:     a.update.detailOpen.Get,
		OnClosed: onClosed,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		TitleFunc: func() string {
			switch a.update.phase.Get() {
			case updater.PhaseDownloading:
				return locales.AttachDownloading(cx)
			case updater.PhaseReady:
				return locales.UpdateReadyTitle(cx)
			case updater.PhaseInstalling:
				return locales.SettingsUpdates(cx)
			default:
				return locales.UpdateDetailsTitle(cx)
			}
		},
		Width: kit.Pt(cx, 440),
		Body: []core.Node{
			core.View{
				Style: core.Style{Padding: kit.EdgesXY(kit.Pt(cx, 20), kit.Pt(cx, 16)), Gap: kit.Pt(cx, 4), FlexShrink: core.NoShrink},
				Children: []core.Node{
					core.Show{
						When: func() bool { return a.updateVersion(cx) != "" },
						Then: func(cx *core.Scope) core.Node {
							return core.Text{
								ContentFunc: func() string { return a.updateVersion(cx) },
								MaxLines:    2, EllipsizeMode: core.EllipsizeTail, Selectable: core.SelectableOn,
								Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary, FontVariant: core.FontTabularNums},
							}
						},
					},
					core.Text{
						ContentFunc: metaLine,
						Style:       core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted, FontVariant: core.FontTabularNums},
					},
				},
			},
			// Release notes card (scrollable when expanded)
			core.Show{
				When: func() bool { return a.update.notesLoading.Get() || a.update.notesMarkdown.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{Padding: core.Edges{Left: kit.Pt(cx, 20), Right: kit.Pt(cx, 20), Bottom: kit.Pt(cx, 16)}, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
						Children: []core.Node{
							core.View{
								Style: core.Style{
									Background:   theme.ColorCard,
									CornerRadius: kit.Pt(cx, 10),
									Overflow:     core.Hidden,
									MinHeight:    core.Pt(kit.Pt(cx, 56)),
								},
								Children: []core.Node{
									core.Show{
										When: a.update.notesLoading.Get,
										Then: func(cx *core.Scope) core.Node {
											return core.View{
												Style: core.Style{
													Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
													Gap: kit.Pt(cx, 8), MinHeight: core.Pt(kit.Pt(cx, 56)), Padding: kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 12)),
												},
												Children: []core.Node{
													nsui.Spinner{Size: kit.Pt(cx, 14), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().TextMuted }},
													core.Text{
														ContentFunc: func() string { return locales.ModalLoading(cx) },
														Style:       core.Style{FontSize: kit.Pt(cx, 12.5), Color: theme.ColorTextMuted},
													},
												},
											}
										},
										Else: func(cx *core.Scope) core.Node {
											return core.Scroll{
												Style: core.Style{MaxHeight: core.Pt(kit.Pt(cx, 280))},
												Children: []core.Node{
													core.View{
														Style: core.Style{Padding: kit.EdgesXY(kit.Pt(cx, 14), kit.Pt(cx, 12)), Gap: kit.Pt(cx, 8)},
														Children: []core.Node{
															a.richTextView(cx, richTextViewOptions{
																DocumentFunc: func() textview.Document {
																	pn := notesDoc.Get()
																	if !a.update.notesExpanded.Get() && pn.truncated {
																		return pn.short
																	}
																	return pn.full
																},
																HoveredLink:       hoveredLink,
																LinkContextMenu:   true,
																Highlighter:       notesHighlighter,
																CodeBlockMaxLines: 8,
																StyleOf:           a.updateNotesTextViewStyle,
															}),
															core.Show{
																When: func() bool {
																	return !a.update.notesExpanded.Get() && notesDoc.Get().truncated
																},
																Then: func(cx *core.Scope) core.Node {
																	return core.View{
																		Style: core.Style{AlignItems: core.AlignStart},
																		Children: []core.Node{
																			base.Button{
																				LabelFunc: func() string { return locales.UpdateShowAll(cx) },
																				OnPress:   func(core.PressEvent) { a.update.notesExpanded.Set(true) },
																				StyleFunc: func() core.Style {
																					return core.Style{
																						Padding:      kit.EdgesXY(0, kit.Pt(cx, 2)),
																						CornerRadius: kit.Pt(cx, 4),
																						Cursor:       core.CursorPointer,
																						FocusVisible: nsui.FocusRing(kit.Pt(cx, 2)),
																					}
																				},
																				Children: []core.Node{
																					core.Text{
																						ContentFunc: func() string { return locales.UpdateShowAll(cx) },
																						Style: core.Style{
																							FontSize:   kit.Pt(cx, 12.5),
																							FontWeight: core.FontWeightSemibold,
																							Color:      theme.ColorAccent,
																							Hover:      &core.Style{TextDecoration: core.TextDecorationUnderline},
																						},
																					},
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
										},
									},
								},
							},
						},
					}
				},
			},
		},
		Footer: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				row := core.View{Style: core.Style{
					Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd,
					Gap: kit.Pt(cx, kit.ControlGap), FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(kit.Pt(cx, 34)),
				}}
				switch a.update.phase.Get() {
				case updater.PhaseDownloading:
					row.Children = []core.Node{
						a.updateProgressRing(cx),
						core.Text{
							ContentFunc: func() string { return updateProgressText(cx, updater.Status(cx)) },
							Style:       core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 12), Color: theme.ColorTextSecondary, FontVariant: core.FontTabularNums},
						},
						kit.CompactButton(cx, func() string { return locales.UpdateBackground(cx) }, kit.ButtonRegular, closeDialog),
					}
				case updater.PhaseReady:
					row.Children = []core.Node{
						kit.CompactButton(cx, func() string { return locales.UpdateInstallOnQuit(cx) }, kit.ButtonRegular, func() {
							updater.InstallOnQuit(a.appScope())
							closeDialog()
						}),
						kit.CompactButtonDisabled(cx, func() string { return locales.UpdateRestartNow(cx) }, kit.ButtonSuggested,
							func() bool { return a.activeCall.Get().Active() }, a.restartToUpdate),
					}
				case updater.PhaseInstalling:
					row.Children = []core.Node{
						nsui.Spinner{Size: kit.Pt(cx, 16), LineWidth: kit.Pt(cx, 2), Tint: func() core.Color { return a.roles().Accent }},
						core.Text{ContentFunc: func() string { return locales.UpdateInstalling(cx) }, Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorTextSecondary}},
					}
				default:
					row.Children = []core.Node{
						kit.CompactButton(cx, func() string { return locales.UpdateLater(cx) }, kit.ButtonRegular, closeDialog),
						kit.CompactButtonDisabled(cx, func() string { return locales.UpdateDownload(cx) }, kit.ButtonSuggested, func() bool {
							u := offer()
							return u.Size <= 0 && u.Page == ""
						}, a.downloadUpdate),
					}
				}
				return row
			}),
		},
	})
}

func (a *App) restartToUpdate() {
	if a.activeCall.GetUntracked().Active() || a.update.phase.GetUntracked() != updater.PhaseReady {
		return
	}
	updater.Install(a.appScope(), func(err error) {
		if err != nil {
			a.showToast(locales.UpdateInstallFailed(a.appScope()))
			return
		}
		a.update.detailOpen.Set(false)
	})
}
