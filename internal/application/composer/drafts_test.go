// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package composer

import (
	"errors"
	"reflect"
	"testing"

	"pingwink/internal/state"
)

func TestDraftRejectsWrongRoomAndEmptySubmissions(t *testing.T) {
	s := NewDrafts(t.Context())
	room := state.TimelineTarget{Room: "!a:e"}
	for _, d := range []Draft{
		{Text: "  "},
		{Reply: state.ReplyRef{EventID: "$reply"}},
		{Edit: state.EditRef{EventID: "$edit"}, Attachments: []uint64{1}},
		{Text: "new", Edit: state.EditRef{EventID: "$edit", RoomID: "!other:e"}},
	} {
		s.EditDraft(room, d)
		if ticket, _ := s.BeginSend(room); ticket != nil {
			t.Fatal("accepted invalid send")
		}
	}
	s.EditDraft(room, Draft{Attachments: []uint64{1}})
	if ticket, _ := s.BeginSend(room); ticket == nil {
		t.Fatal("attachment without text was rejected")
	}
}

func TestDeliveryDuringPreedit(t *testing.T) {
	target := state.TimelineTarget{Room: "!garden:test"}
	other := state.TimelineTarget{Room: target.Room, Thread: "$root"}
	for _, commit := range []bool{true, false} {
		drafts := NewDrafts(t.Context())
		drafts.EditDraft(target, Draft{Text: "first"})
		drafts.EditDraft(other, Draft{Text: "thread"})
		if !drafts.CanSend(target) || drafts.Sending(target) {
			t.Fatal("incorrect initial state")
		}
		send, _ := drafts.BeginSend(target)
		if send == nil || !drafts.Sending(target) || drafts.CanSend(target) {
			t.Fatal("duplicate dispatch allowed")
		}
		drafts.Composition(target, true)
		if !send.Finish(nil) || send.Finish(nil) || drafts.Draft(target).Text != "first" || drafts.Sending(target) {
			t.Fatal("accepted delivery disturbed preedit")
		}
		if drafts.CanSend(target) || !drafts.CanSend(other) {
			t.Fatal("composition crossed targets")
		}
		if commit {
			drafts.EditDraft(target, Draft{Text: "first猫", Anchor: 6, Caret: 6})
			if duplicate, _ := drafts.BeginSend(target); duplicate != nil {
				t.Fatal("submitted before composition end")
			}
		}
		drafts.Composition(target, false)
		if commit {
			if !drafts.CanSend(target) || drafts.Draft(target).Text != "first猫" {
				t.Fatal("commit consumed by earlier delivery")
			}
		} else if drafts.Draft(target).Text != "" || drafts.CanSend(target) {
			t.Fatal("cancel retained delivered draft")
		}
	}
}

func TestCompositionWithFailedOrEmptyDraft(t *testing.T) {
	drafts := NewDrafts(t.Context())
	target := state.TimelineTarget{Room: "!garden:test"}
	drafts.Composition(target, true)
	drafts.Composition(target, false)
	if len(drafts.entries) != 0 {
		t.Fatal("empty preedit retained")
	}
	drafts.EditDraft(target, Draft{Text: "keep"})
	send, _ := drafts.BeginSend(target)
	drafts.Composition(target, true)
	if !send.Finish(errors.New("offline")) || drafts.CanSend(target) {
		t.Fatal("failed delivery bypassed composition")
	}
	drafts.Composition(target, false)
	if !drafts.CanSend(target) || drafts.Draft(target).Text != "keep" {
		t.Fatal("failed draft cannot retry")
	}
	drafts.Close()
	drafts.Composition(target, true)
	if drafts.CanSend(target) || drafts.Sending(target) {
		t.Fatal("closed session revived")
	}
}

func TestDraftPerTimelineNotNavigationPath(t *testing.T) {
	s := NewDrafts(t.Context())
	room := state.TimelineTarget{Room: "!r:e"}
	thread := state.TimelineTarget{Room: room.Room, Thread: "$root"}
	other := state.TimelineTarget{Room: "!s:e"}
	original := Draft{
		Text: "hi 🐈", Anchor: 5, Caret: 1,
		Reply: state.ReplyRef{EventID: "$reply"}, DismissedURL: "https://example.org",
		Attachments: []uint64{12, 19},
	}
	s.EditDraft(room, original)
	s.EditDraft(thread, Draft{Text: "thread", Edit: state.EditRef{RoomID: room.Room, EventID: "$edit"}})
	s.EditDraft(other, Draft{Text: "other"})
	s.Draft(room).Attachments[0] = 100
	if !reflect.DeepEqual(s.Draft(room), original) || s.Draft(thread).Edit.EventID != "$edit" || s.Draft(other).Text != "other" {
		t.Fatal("draft ownership or selection lost")
	}
	mainSend, sent := s.BeginSend(room)
	sent.Attachments[0] = 42
	if duplicate, _ := s.BeginSend(room); duplicate != nil || !reflect.DeepEqual(s.Draft(room), original) {
		t.Fatal("pending submission shared a mutable buffer or could send twice")
	}
	s.EditDraft(room, Draft{Text: "different"})
	s.EditDraft(room, original)
	s.Select(room, 5, 0)
	if mainSend.Finish(nil) || s.Draft(room).Text != original.Text || s.Draft(room).Caret != 0 {
		t.Fatal("same-text re-edit was consumed")
	}
	threadSend, _ := s.BeginSend(thread)
	if !threadSend.Finish(errors.New("failed")) || s.Draft(thread).Text != "thread" {
		t.Fatal("failed edit lost")
	}
	retry, _ := s.BeginSend(thread)
	if !retry.Finish(nil) || s.Draft(thread).Text != "" || s.Draft(room).Text == "" {
		t.Fatal("successful retry cleared the wrong target")
	}
	late, _ := s.BeginSend(room)
	s.Close()
	next := NewDrafts(t.Context())
	next.EditDraft(room, Draft{Text: "replacement"})
	if late.Finish(nil) || s.Draft(room).Text != "" || next.Draft(room).Text != "replacement" {
		t.Fatal("old submission crossed sign-ins")
	}
}

func TestContinuedEdit(t *testing.T) {
	target := state.TimelineTarget{Room: "!r:test"}
	for _, mode := range []string{"continued", "equal", "failed", "canceled", "commit", "cancel preedit"} {
		t.Run(mode, func(t *testing.T) {
			s := NewDrafts(t.Context())
			initial := Draft{Text: " first ", Edit: state.EditRef{RoomID: target.Room, EventID: "$own", OrigBody: "old"}}
			s.EditDraft(target, initial)
			save, _ := s.BeginSend(target)
			if mode == "canceled" {
				s.EditDraft(target, Draft{})
				s.EditDraft(target, initial)
				if save.Finish(nil) || !reflect.DeepEqual(s.Draft(target), initial) {
					t.Fatal("reopened edit changed")
				}
				return
			}
			next := initial
			next.Text, next.Anchor, next.Caret = "newer", 4, 1
			if mode == "commit" || mode == "cancel preedit" {
				s.Composition(target, true)
				if !save.Finish(nil) || s.Draft(target).Text != initial.Text {
					t.Fatal("disturbed preedit")
				}
				if mode == "cancel preedit" {
					s.Composition(target, false)
					if !s.Draft(target).empty() {
						t.Fatal("canceled preedit retained confirmed work")
					}
					return
				}
				next.Edit = s.Draft(target).Edit
				s.EditDraft(target, next)
				s.Composition(target, false)
			} else {
				s.EditDraft(target, next)
				if mode == "equal" {
					next.Text = initial.Text
					s.EditDraft(target, next)
				}
				if s.CanSend(target) || !s.Sending(target) {
					t.Fatal("overlapping replacements")
				}
				var err error
				if mode == "failed" {
					err = errors.New("offline")
				}
				if !save.Finish(err) {
					t.Fatal("did not release pending edit")
				}
			}
			if mode != "failed" {
				next.Edit.OrigBody = "first"
			}
			if save.Finish(nil) || !reflect.DeepEqual(s.Draft(target), next) || s.Failed(target) || !s.CanSend(target) {
				t.Fatal("wrong continuation", s.Draft(target))
			}
		})
	}
}

func TestDraftTextObservation(t *testing.T) {
	s := NewDrafts(t.Context())
	room := state.TimelineTarget{Room: "!r:test"}
	thread := state.TimelineTarget{Room: room.Room, Thread: "$thread"}
	var first, second []string
	stop := s.WatchText(room, func(v string) {
		if got := s.Draft(room).Text; got != v {
			t.Fatalf("notification %q before publication %q", v, got)
		}
		first = append(first, v)
	})
	s.EditDraft(thread, Draft{Text: "separate"})
	s.EditDraft(room, Draft{Text: "hello"})
	s.Select(room, 0, 3)
	s.EditDraft(room, Draft{Text: "hello", Anchor: 3, Caret: 3})
	ticket, _ := s.BeginSend(room)
	s.Composition(room, true)
	ticket.Finish(nil)
	if !reflect.DeepEqual(first, []string{"hello"}) {
		t.Fatal("preedit or another task published text", first)
	}
	detach := s.WatchText(room, func(v string) { second = append(second, v) })
	s.Composition(room, false)
	s.EditDraft(room, Draft{Text: "retry"})
	ticket, _ = s.BeginSend(room)
	ticket.Finish(errors.New("retry"))
	stop()
	stop()
	s.EditDraft(room, Draft{})
	s.EditDraft(room, Draft{Text: "send"})
	ticket, _ = s.BeginSend(room)
	ticket.Finish(nil)
	if !reflect.DeepEqual(first, []string{"hello", "", "retry"}) || !reflect.DeepEqual(second, []string{"", "retry", "", "send", ""}) {
		t.Fatal(first, second)
	}
	detach()
	if len(s.watchers) != 0 {
		t.Fatal("retained disposed observer")
	}
	cancel := s.WatchText(room, func(string) { t.Error("late publication") })
	s.Close()
	s.EditDraft(room, Draft{Text: "late"})
	cancel()
	if s.watchers != nil {
		t.Fatal("observer outlived sign-in")
	}
}
