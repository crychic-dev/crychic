// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package composer keeps drafts and pending sends independent of the active view.
package composer

import (
	"context"
	"slices"
	"strings"

	"pingwink/internal/state"
)

// Draft stores plain data; attachment handles refer to uploads owned by this target.
type Draft struct {
	Text          string
	Anchor, Caret int // UTF-16 offsets, including backwards selections.
	Reply         state.ReplyRef
	Edit          state.EditRef
	DismissedURL  string
	Attachments   []uint64
}

func (d Draft) clone() Draft {
	d.Attachments = slices.Clone(d.Attachments)
	return d
}

// Drafts belongs to one sign-in and is accessed on its owner queue.
type Drafts struct {
	ctx      context.Context
	entries  map[state.TimelineTarget]*draftEntry
	watchers map[state.TimelineTarget]map[*func(string)]struct{}
}

func NewDrafts(ctx context.Context) *Drafts {
	return &Drafts{ctx: ctx, entries: make(map[state.TimelineTarget]*draftEntry)}
}

func (s *Drafts) Close() {
	s.entries = nil
	s.watchers = nil
}

// WatchText follows committed text on the owner queue, not selection or preedit.
// A mounted row may briefly overlap its successor when changing presentations.
func (s *Drafts) WatchText(target state.TimelineTarget, changed func(string)) func() {
	if s.closed() || target.Room == "" {
		return func() {}
	}
	if s.watchers == nil {
		s.watchers = make(map[state.TimelineTarget]map[*func(string)]struct{})
	}
	if s.watchers[target] == nil {
		s.watchers[target] = make(map[*func(string)]struct{})
	}
	s.watchers[target][&changed] = struct{}{}
	return func() {
		delete(s.watchers[target], &changed)
		if len(s.watchers[target]) == 0 {
			delete(s.watchers, target)
		}
	}
}

func (s *Drafts) textChanged(target state.TimelineTarget, before, after string) {
	if before != after {
		for changed := range s.watchers[target] {
			(*changed)(after)
		}
	}
}

func (s *Drafts) remove(target state.TimelineTarget, entry *draftEntry) {
	delete(s.entries, target)
	s.textChanged(target, entry.draft.Text, "")
}

func (s *Drafts) closed() bool { return s.entries == nil || s.ctx.Err() != nil }

type draftEntry struct {
	draft      Draft
	sending    *Submission
	retry      Delivery
	failed     bool
	composing  bool
	clearOnEnd bool
}

func (s *Drafts) Draft(target state.TimelineTarget) Draft {
	if entry := s.entries[target]; entry != nil && !s.closed() {
		return entry.draft.clone()
	}
	return Draft{}
}

func (d Draft) empty() bool {
	return d.Text == "" && d.Reply.EventID == "" && d.Edit.EventID == "" && d.DismissedURL == "" && len(d.Attachments) == 0
}

// Composition brackets the native preedit without copying its uncommitted text.
func (s *Drafts) Composition(target state.TimelineTarget, active bool) {
	if s.closed() || target.Room == "" {
		return
	}
	entry := s.entries[target]
	if entry == nil {
		if active {
			s.entries[target] = &draftEntry{composing: true}
		}
		return
	}
	entry.composing = active
	if !active && (entry.clearOnEnd || entry.draft.empty()) {
		s.remove(target, entry)
	}
}

// EditDraft invalidates a pending submission even for a return to identical text.
func (s *Drafts) EditDraft(target state.TimelineTarget, d Draft) {
	if s.closed() || target.Room == "" {
		return
	}
	entry := s.entries[target]
	if d.empty() && (entry == nil || !entry.composing) {
		if entry != nil {
			s.remove(target, entry)
		}
		return
	}
	if entry == nil {
		entry = &draftEntry{}
		s.entries[target] = entry
	}
	before := entry.draft.Text
	d.Attachments = append(entry.draft.Attachments[:0], d.Attachments...)
	if entry.sending != nil && d.Edit.EventID != "" && entry.draft.Edit == d.Edit {
		// A second replacement must compare against the first confirmed body.
		// Its newer input is never consumed by that confirmation.
		entry.sending.continued = true
	} else {
		entry.sending = nil
	}
	entry.draft = d
	entry.retry, entry.failed = nil, false
	entry.clearOnEnd = false
	s.textChanged(target, before, d.Text)
}

func (s *Drafts) Select(target state.TimelineTarget, anchor, caret int) {
	if entry := s.entries[target]; entry != nil && !s.closed() {
		entry.draft.Anchor, entry.draft.Caret = anchor, caret
	}
}

// Delivery belongs to one revision. Only a completed failure can be
// attempted again, with a fresh view of the same destination.
type Delivery func(context.Context, *state.TimelineView, state.TimelineStream) error

type Submission struct {
	owner     *Drafts
	target    state.TimelineTarget
	delivery  Delivery
	editBody  string
	continued bool
}

// Bind runs on the owner queue. A retry keeps the original operation,
// including its formatting choice and any unconfirmed transaction.
func (send *Submission) Bind(start func() Delivery) Delivery {
	if send.delivery == nil {
		send.delivery = start()
	}
	return send.delivery
}

func (s *Drafts) Failed(target state.TimelineTarget) bool {
	entry := s.entries[target]
	return !s.closed() && entry != nil && entry.failed
}

func (s *Drafts) Sending(target state.TimelineTarget) bool {
	entry := s.entries[target]
	return !s.closed() && entry != nil && entry.sending != nil
}

func (s *Drafts) CanSend(target state.TimelineTarget) bool {
	entry := s.entries[target]
	if s.closed() || entry == nil || entry.sending != nil || entry.composing {
		return false
	}
	d := &entry.draft
	if d.Edit.EventID != "" && d.Edit.RoomID != "" && d.Edit.RoomID != target.Room {
		return false
	}
	return strings.TrimSpace(d.Text) != "" || (d.Edit.EventID == "" && len(d.Attachments) > 0)
}

func (s *Drafts) BeginSend(target state.TimelineTarget) (*Submission, Draft) {
	if !s.CanSend(target) {
		return nil, Draft{}
	}
	entry := s.entries[target]
	entry.sending = &Submission{owner: s, target: target, delivery: entry.retry}
	if entry.draft.Edit.EventID != "" {
		entry.sending.editBody = strings.TrimSpace(entry.draft.Text)
	}
	entry.retry, entry.failed = nil, false
	return entry.sending, entry.draft.clone()
}

// Finish consumes a submitted draft only if nothing newer has replaced it.
func (send *Submission) Finish(err error) bool {
	s := send.owner
	entry := s.entries[send.target]
	if s.closed() || entry == nil || entry.sending != send {
		return false
	}
	entry.sending = nil
	if err == nil && send.editBody != "" {
		entry.draft.Edit.OrigBody = send.editBody
	}
	if send.continued {
		return true
	}
	if err != nil {
		entry.retry, entry.failed = send.delivery, true
	} else if entry.composing {
		entry.clearOnEnd = true
	} else {
		s.remove(send.target, entry)
	}
	return true
}
