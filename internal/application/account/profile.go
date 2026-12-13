// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package account owns editable account fields and their request identities.
package account

import (
	"context"
	"strings"
)

type ProfileValues struct {
	Name, Status, TimeZone string
}

// Profile holds the editable account fields, not the user's published profile document.
type Profile struct {
	ctx                    context.Context
	Name, Status, TimeZone *Field
	editingName            bool
}

func NewProfile(ctx context.Context, initial ProfileValues) *Profile {
	field := func(value string) *Field {
		return &Field{ctx: ctx, saved: value, text: value}
	}
	return &Profile{
		ctx:      ctx,
		Name:     field(initial.Name),
		Status:   field(initial.Status),
		TimeZone: field(initial.TimeZone),
	}
}

func (p *Profile) Context() context.Context { return p.ctx }

func (p *Profile) EditingName() bool { return p.editingName }

func (p *Profile) EditName() {
	if !p.editingName {
		p.Name.reset()
		p.editingName = true
	}
}

func (p *Profile) CancelName() {
	p.Name.reset()
	p.editingName = false
}

// Field tracks edit identity separately from the last accepted server value.
type Field struct {
	ctx         context.Context
	saved, text string
	revision    uint64
	dirty       bool
	err         error
	reading     *FieldRead
	writing     *FieldWrite
}

func (f *Field) Text() string  { return f.text }
func (f *Field) Saved() string { return f.saved }
func (f *Field) Dirty() bool   { return f.dirty }
func (f *Field) Err() error    { return f.err }
func (f *Field) Saving() bool  { return f.writing != nil }

// ProtectInput keeps a read or normalization already in flight from
// replacing a native preedit. Only committed text changes the draft.
func (f *Field) ProtectInput() {
	f.revision++
	f.reading = nil
}

func (f *Field) Edit(text string) {
	f.ProtectInput()
	f.text = text
	f.dirty = true
	f.err = nil
}

func (f *Field) reset() {
	f.Edit(f.saved)
	f.dirty = false
}

type FieldRead struct {
	field    *Field
	revision uint64
}

// BeginRead reserves a refresh only for an untouched field.
func (f *Field) BeginRead() *FieldRead {
	if f.ctx.Err() != nil || f.dirty || f.Saving() {
		return nil
	}
	f.reading = &FieldRead{field: f, revision: f.revision}
	return f.reading
}

func (read *FieldRead) Finish(value string, err error) bool {
	f := read.field
	if f.ctx.Err() != nil || f.reading != read || f.revision != read.revision {
		return false
	}
	f.reading = nil
	f.err = err
	if err == nil {
		f.saved = value
		f.reset()
	}
	return true
}

type FieldWrite struct {
	field    *Field
	revision uint64
	value    string
}

func (f *Field) BeginWrite() *FieldWrite {
	if f.ctx.Err() != nil || f.Saving() {
		return nil
	}
	f.reading = nil
	f.err = nil
	f.writing = &FieldWrite{field: f, revision: f.revision, value: strings.TrimSpace(f.text)}
	return f.writing
}

func (write *FieldWrite) Value() string { return write.value }

// Finish reports whether this result still describes the visible input.
func (write *FieldWrite) Finish(err error) bool {
	f := write.field
	if f.ctx.Err() != nil || f.writing != write {
		return false
	}
	f.writing = nil
	if err == nil {
		f.saved = write.value
	}
	if f.revision != write.revision {
		return false
	}
	f.err = err
	if err == nil {
		f.reset()
	}
	return true
}

func (p *Profile) FinishName(write *FieldWrite, err error) bool {
	if write.field != p.Name || !write.Finish(err) {
		return false
	}
	if err == nil {
		p.editingName = false
	}
	return true
}
