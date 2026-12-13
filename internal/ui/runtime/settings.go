// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package runtime

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"pingwink/internal/application/account"
	"pingwink/internal/application/session"
	"pingwink/internal/config"
	"pingwink/internal/locales"
	"pingwink/internal/state"
	"pingwink/internal/ui/client/settings"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/features/account/profile"
	"pingwink/internal/ui/features/settings/appearance"
	"pingwink/internal/ui/foundation/typography"
)

type destination int

const (
	index destination = iota
	identity
	colors
)

func (a Account) seed() account.ProfileValues {
	var v account.ProfileValues
	a.Store.WithRLock(func(s *state.Store) {
		v = account.ProfileValues{Name: s.Account.DisplayName, Status: s.StatusMessages[a.User], TimeZone: s.Account.TimeZone}
	})
	if a.Profile.ValidZone == nil || !a.Profile.ValidZone(v.TimeZone) {
		v.TimeZone = ""
	}
	return v
}

type accountEntries struct{ sidebar, compact core.Ref }

func (entries *accountEntries) settings(cx *core.Scope, a Account, tasks *session.Session, nav Navigation, composing func() bool, background *backdrop) (func(*core.Scope, *core.Ref) core.Node, core.Node, func() bool) {
	owner := cx
	current := core.NewSignal[*account.Profile](cx, nil)
	opened := func() bool { return current.Get() != nil }
	cx.Cleanup(tasks.CloseProfile)
	label := func() string { return locales.SidebarAccountSettings(cx) }
	entry := func(cx *core.Scope, ref *core.Ref) core.Node {
		open := func() {
			if opened() || composing() || !a.Available() {
				return
			}
			p := tasks.OpenProfile(a.seed())
			if p == nil {
				return
			}
			ref.Focus()
			current.Set(p)
		}
		b := gtk.Action(cx, "account-settings", label, open)
		if ref == &entries.compact {
			b = gtk.IconAction(cx, "account-settings", label, lucide.Settings(), open)
		}
		b.Ref = ref
		b.Disabled = composing
		return b
	}
	modal := core.Dynamic(func(cx *core.Scope) core.Node {
		p := current.Get()
		if p == nil {
			return nil
		}
		form := profile.New(cx, p, a.Profile, a.Available, composing)
		confirm := core.NewSignal(cx, false)
		var prior *core.Ref
		dismiss := func() {
			if current.Get() != p {
				return
			}
			current.Set(nil)
			tasks.CloseProfile()
			// Only an explicit dismissal returns focus. Geometry can replace
			// the sidebar entry with the compact conversation entry and back.
			target := &entries.sidebar
			if b, mounted := entries.compact.Bounds(); mounted && b.Size.Width > 0 {
				target = &entries.compact
			}
			gtk.ReturnFocus(owner, target, func() bool { return !opened() && a.Available() })
		}
		close := func() {
			if composing() || confirm.Get() {
				return
			}
			if form.Dirty() {
				prior = core.FocusedRef(cx)
				confirm.Set(true)
				return
			}
			dismiss()
		}
		var initial config.Preferences
		cx.Untrack(func() { initial = nav.Preferences() })
		values := core.NewSignal(cx, appearance.From(initial))
		opts := appearance.Options{Values: values.Get}
		live := func() bool {
			return !cx.Disposed() && a.Available() && p.Context().Err() == nil && current.Get() == p && !confirm.Get()
		}
		if nav.SaveAppearance != nil {
			opts.Apply = func(edit func(*config.Preferences)) {
				if !live() {
					return
				}
				saved := nav.SaveAppearance(edit)
				values.Set(appearance.From(saved))
				background.reflect(saved)
			}
		}
		opts.Background = background.controls(cx, live, opts.Apply)
		panel := preferences(cx, composing, string(a.User), form, opts, close, nav)
		cancel := func() {
			confirm.Set(false)
			if prior != nil {
				gtk.ReturnFocus(cx, prior, func() bool { return current.Get() == p && !confirm.Get() })
				prior = nil
			}
		}
		question := func() string { return locales.ProfileDiscardQuestion(cx) }
		keep := gtk.Action(cx, "keep-editing", func() string { return locales.ProfileKeepEditing(cx) }, cancel)
		keep.AutoFocus = true
		discard := gtk.Dialog(cx, "confirm-discard", confirm.Get, cancel, question,
			gtk.Line(cx, question, typography.Heading), keep, gtk.Action(cx, "discard", func() string { return locales.ProfileDiscard(cx) }, dismiss))
		return gtk.Preferences(cx, opened, close, label, panel, gtk.Toast(cx, form.Notice), discard)
	})
	return entry, modal, opened
}

func preferences(cx *core.Scope, composing func() bool, user string, form *profile.Form, opts appearance.Options, close func(), nav Navigation) core.Node {
	width := core.NewSignal(cx, core.Points(0))
	scale := func() core.Points { return core.Points(max(1, cx.Env().FontScale())) }
	left := func() core.Points { return 60 + 168*scale() }
	wide := func() bool {
		return width.Get() >= left()+12+100+260*scale()
	}
	page := core.NewSignal(cx, index)
	var back, profileRef, appearanceRef core.Ref
	backButton := gtk.Action(cx, "settings-back", func() string { return locales.CommonBack(cx) }, func() {
		if composing() {
			return
		}
		from := page.Get()
		page.Set(index)
		if from == colors {
			appearanceRef.Focus()
		} else {
			profileRef.Focus()
		}
	})
	backButton.Ref = &back
	backButton.Disabled = composing
	backButton.StyleFunc = func() core.Style {
		s := gtk.Flat(cx)
		if page.Get() == index || wide() {
			s.Display = core.DisplayNone
		}
		return s
	}
	row := func(k destination, key string, ref *core.Ref, title func(*core.Scope) string) gtk.Row {
		return gtk.Row{Key: key, Label: func() string { return title(cx) }, Ref: ref, Selected: func() bool { return page.Get() == k }, Disabled: composing, Activate: func() {
			if composing() {
				return
			}
			page.Set(k)
			if !wide() {
				back.Focus()
			}
		}}
	}
	rows := []gtk.Row{row(identity, "settings-profile", &profileRef, locales.SettingsTabProfile), row(colors, "settings-appearance", &appearanceRef, locales.SettingsTabAppearance)}
	rows[0].Icon = lucide.UserRound()
	rows[1].Icon = lucide.SunMoon()
	title := func() string {
		if !wide() && page.Get() != index {
			return rows[page.Get()-1].Label()
		}
		return locales.SidebarAccountSettings(cx)
	}
	header := core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{backButton, core.View{Style: gtk.Fill(), Children: []core.Node{gtk.Line(cx, title, typography.Heading)}}, gtk.IconAction(cx, "settings-close", func() string { return locales.CommonClose(cx) }, lucide.X(), close)}}
	list := core.Scroll{TestID: "settings-index", StyleFunc: func() core.Style {
		s := gtk.Fill()
		if wide() {
			s = core.Style{Width: core.Pt(left())}
		} else if page.Get() != index {
			s.Display = core.DisplayNone
		}
		return s
	}, Children: []core.Node{settings.Account(cx, user, rows)}}
	detail := core.Scroll{TestID: "settings-detail", AnchorContent: true, StyleFunc: func() core.Style {
		s := gtk.Fill()
		if page.Get() == index {
			s.Display = core.DisplayNone
		}
		return s
	}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		switch page.Get() {
		case identity:
			return form.Page(cx, user)
		case colors:
			return opts.Page(cx)
		}
		return nil
	})}}
	s := gtk.Fill()
	s.Direction = core.Row
	s.Gap = 12
	cx.Effect(func() {
		if wide() && page.Get() == index {
			page.Set(identity)
		}
	})
	body := core.View{Style: s, OnLayout: func(b core.Bounds) { width.Set(b.Size.Width) }, Children: []core.Node{list, detail}}
	var retry core.Node
	if nav.SaveState != nil && nav.RetrySave != nil {
		b := gtk.Action(cx, "settings-retry", func() string { return locales.MsgRetry(cx) }, nav.RetrySave)
		b.Disabled = func() bool { return nav.SaveState() == config.SaveRetrying }
		b.Busy = b.Disabled
		retry = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(36)}, Children: []core.Node{
			core.View{Style: gtk.Fill(), Children: []core.Node{gtk.Feedback(cx, "save-error", func() string {
				if nav.SaveState() == config.SaveOK {
					return ""
				}
				return locales.PreferencesNotSaved(cx)
			})}},
			core.Show{When: func() bool { return nav.SaveState() != config.SaveOK }, Then: func(*core.Scope) core.Node { return b }},
		}}
	}
	return core.View{Style: gtk.Fill(), Children: []core.Node{header, body, retry}}
}
