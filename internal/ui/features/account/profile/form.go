// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package profile

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"pingwink/internal/application/account"
	"pingwink/internal/locales"
	"pingwink/internal/ui/design/gtk"
	"pingwink/internal/ui/foundation/typography"
)

type Write func(context.Context, string) error

// Operations are bound once to the authenticated generation. Permission
// readers stay live, including while a write is in flight.
type Operations struct {
	Name, Status, Zone   Write
	AllowName, AllowZone func() bool
	ValidZone            func(string) bool
}

type Form struct {
	task               *account.Profile
	name, status, zone field
	composing          func() bool
	saved              *core.Signal[*field]
	stop               func() bool
}

type field struct {
	owner      *core.Scope
	task       *account.Field
	version    *core.Signal[int]
	allowed    func() bool
	write      Write
	validate   func(string) bool
	finishName func(*account.FieldWrite, error) bool
}

func New(cx *core.Scope, p *account.Profile, op Operations, live, composing func() bool) *Form {
	bind := func(f *account.Field, save Write, allow func() bool) field {
		return field{owner: cx, task: f, version: core.NewSignal(cx, 0), write: save, allowed: func() bool {
			return p.Context().Err() == nil && live() && save != nil && allow != nil && allow()
		}}
	}
	form := &Form{task: p, composing: composing, saved: core.NewSignal[*field](cx, nil),
		name: bind(p.Name, op.Name, op.AllowName), status: bind(p.Status, op.Status, func() bool { return true }),
		zone: bind(p.TimeZone, op.Zone, func() bool { return op.ValidZone != nil && op.AllowZone != nil && op.AllowZone() })}
	form.zone.validate = op.ValidZone
	form.name.finishName = p.FinishName
	return form
}

func (f *Form) Dirty() bool {
	return f.task.Name.Dirty() || f.task.Status.Dirty() || f.task.TimeZone.Dirty()
}

func (f *field) changed() { f.version.Update(func(i int) int { return i + 1 }) }

var invalidZone = errors.New("invalid time zone")

func (form *Form) Notice() string {
	b := form.saved.Get()
	if b == nil {
		return ""
	}
	cx := b.owner
	switch b {
	case &form.name:
		return locales.SettingsNameUpdated(cx)
	case &form.status:
		if b.task.Saved() == "" {
			return locales.SettingsStatusCleared(cx)
		}
		return locales.SettingsStatusUpdated(cx)
	default:
		if b.task.Saved() == "" {
			return locales.SettingsTimeZoneCleared(cx)
		}
		return locales.SettingsTimeZoneUpdated(cx)
	}
}

func (form *Form) apply(f *field) {
	ctx := form.task.Context()
	if !f.allowed() || !f.task.Dirty() {
		return
	}
	ticket := f.task.BeginWrite()
	if ticket == nil {
		return
	}
	value := ticket.Value()
	if f.validate != nil && value != "" && !f.validate(value) {
		ticket.Finish(invalidZone)
		f.changed()
		return
	}
	f.changed()
	go func() {
		err := f.write(ctx, value)
		f.owner.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if !f.allowed() {
				err = context.Canceled
			}
			var accepted bool
			if f.finishName != nil {
				accepted = f.finishName(ticket, err)
			} else {
				accepted = ticket.Finish(err)
			}
			if accepted && err == nil {
				if form.stop != nil {
					form.stop()
				}
				form.saved.Set(f)
				form.stop = f.owner.AfterFunc(3*time.Second, func() { form.saved.Set(nil) })
			}
			// A superseded result still releases the field's busy affordance.
			f.changed()
		})
	}()
}

func (f *Form) entry(cx *core.Scope, b *field, key string, label, save func(*core.Scope) string, focus bool) core.Node {
	message := func() string {
		b.version.Get()
		if !b.allowed() {
			return locales.ProfileUnsupported(cx)
		}
		switch b.task.Err() {
		case nil:
			return ""
		case invalidZone:
			return locales.ErrInvalidTimeZone(cx)
		default:
			return locales.ProfileSaveFailed(cx)
		}
	}
	pending := func() bool { b.version.Get(); return b.task.Saving() }
	apply := func() {
		if !f.composing() {
			f.apply(b)
		}
	}
	input := core.Input{TestID: key, LabelFunc: func() string { return label(cx) }, AutoFocus: focus, SubmitBehavior: core.SubmitBehaviorSubmit,
		Value:    func() string { b.version.Get(); return b.task.Text() },
		Disabled: func() bool { return !b.allowed() },
		Invalid:  func() bool { b.version.Get(); return b.task.Err() != nil }, AccessibilityDescriptionFunc: message,
		OnChange: func(s string) {
			if b.allowed() {
				if f.saved.Get() == b {
					f.saved.Set(nil)
				}
				b.task.Edit(s)
				b.changed()
			}
		},
		OnCompositionChange: func(c core.Composition) {
			if c.Composing {
				b.task.ProtectInput()
			}
		},
		OnSubmit: func(string) { apply() }}
	button := gtk.Apply(cx, key+"-save", func() string { return save(cx) }, apply, pending, func() bool { return !b.allowed() || !b.task.Dirty() || f.composing() })
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{gtk.Field(cx, input, button), gtk.Feedback(cx, key+"-feedback", message)}}
}

func (f *Form) Page(cx *core.Scope, user string) core.Node {
	editing := core.NewMemo(cx, func() bool { f.name.version.Get(); return f.task.EditingName() })
	focusEdit := false
	name := core.Dynamic(func(cx *core.Scope) core.Node {
		if editing.Get() {
			focus := focusEdit
			focusEdit = false
			cancel := gtk.Action(cx, "name-cancel", func() string { return locales.CommonCancel(cx) }, func() {
				if !f.composing() {
					f.task.CancelName()
					f.name.changed()
				}
			})
			cancel.Disabled = f.composing
			return core.View{Children: []core.Node{f.entry(cx, &f.name, "profile-name", locales.SettingsDisplayName, locales.SettingsSaveDisplayName, focus), cancel}}
		}
		edit := gtk.IconAction(cx, "name-edit", func() string { return locales.SettingsEditDisplayName(cx) }, lucide.Pencil(), func() {
			if f.name.allowed() && !f.composing() {
				focusEdit = true
				f.task.EditName()
				f.name.changed()
			}
		})
		edit.Disabled = func() bool { return !f.name.allowed() || f.composing() }
		title := gtk.Line(cx, func() string {
			f.name.version.Get()
			if s := strings.TrimSpace(f.task.Name.Saved()); s != "" {
				return s
			}
			return locales.SettingsDisplayName(cx)
		}, typography.Heading)
		title.MaxLines = 0
		return core.View{Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter}, Children: []core.Node{core.View{Style: gtk.Fill(), Children: []core.Node{title}}, edit}}, gtk.Feedback(cx, "name-policy", func() string {
			if !f.name.allowed() {
				return locales.ProfileUnsupported(cx)
			}
			return ""
		})}}
	})
	identity := gtk.Line(cx, func() string { return user }, typography.Body)
	identity.TestID = "profile-user"
	identity.Selectable = core.SelectableOn
	identity.MaxLines = 0
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{identity, name,
		f.entry(cx, &f.status, "profile-status", locales.SettingsStatusMessage, locales.SettingsSetStatus, false),
		f.entry(cx, &f.zone, "profile-zone", locales.SettingsTimeZone, locales.SettingsSaveTimeZone, false)}}
}
