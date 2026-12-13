// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

func realEvent(e id.EventID) bool {
	return len(e) > 1 && e[0] == '$' && !strings.ContainsAny(string(e), " \t\r\n")
}

func (d *textDelivery) editable(m *state.Message, target state.TimelineTarget) bool {
	return m.EditableTextBy(d.account.user) && m.RoomID == target.Room && m.ThreadRoot == target.Thread &&
		m.EventID != target.Thread && m.Body == d.edit.OrigBody
}

func (d *textDelivery) validRelation(st *state.Store, target state.TimelineTarget) bool {
	ref := d.reply.EventID
	if d.edit.EventID != "" {
		if ref != "" || d.edit.RoomID != target.Room {
			return false
		}
		ref = d.edit.EventID
	}
	if target.Thread != "" && !realEvent(target.Thread) {
		return false
	}
	if ref == "" {
		return true
	}
	if !realEvent(ref) {
		return false
	}
	list := st.Timelines[target.Room]
	if target.Thread != "" {
		list = st.ThreadTimelines[target.Room].Messages
	}
	i := state.MessageIndexInSlice(list, ref)
	// Up chooses live history even while the main reader shows a jump.
	if i < 0 && target.Thread == "" {
		if f := st.FocusedTimelines[target.Room]; f != nil {
			list = f.Messages
			i = state.MessageIndexInSlice(list, ref)
		}
	}
	if i < 0 {
		return false
	}
	m := list[i]
	if d.edit.EventID != "" {
		return d.editable(m, target)
	}
	inThread := m.ThreadRoot == target.Thread || m.EventID == target.Thread && m.ThreadRoot == ""
	return inThread && m.RoomID == target.Room && m.Sender != "" && m.Sender == d.reply.Sender &&
		!m.IsPending && !m.IsRedacted && !m.IsStatus && m.SendError == ""
}

func (d *textDelivery) content(ctx context.Context, target state.TimelineTarget) (*event.MessageEventContent, error) {
	a := d.account
	s := a.service
	text := d.text
	if d.edit.EventID == "" {
		if _, _, command := ParseSlashCommand(text); command {
			return nil, errTextUnavailable
		}
		if strings.HasPrefix(text, "//") {
			text = text[1:]
		}
	}
	var packs []state.CustomEmojiPack
	if d.formatted && strings.Contains(text, ":") {
		packs = imagePacksForUsage(ctx, s.store, a.hi.DB, a.user, target.Room, "emoticon")
	}
	var members []state.Member
	if d.formatted && strings.Contains(text, "@") {
		members = s.roomMembersSnapshot(target.Room)
	}
	content := BuildTextContentFull(text, d.formatted, packs, members)
	if content.Mentions == nil {
		content.Mentions = &event.Mentions{}
	}
	mentions := content.Mentions
	if d.reply.EventID != "" && !mentions.Has(d.reply.Sender) {
		mentions.UserIDs = append(mentions.UserIDs, d.reply.Sender)
	}
	mentions.UserIDs = slices.DeleteFunc(mentions.UserIDs, func(u id.UserID) bool { return u == a.user })
	if d.edit.EventID != "" {
		if err := d.replacement(ctx, content); err != nil {
			return nil, err
		}
	} else {
		content.RelatesTo, _ = s.relatesTo(target.Room, Relation{ReplyTo: &d.reply, Thread: target.Thread})
	}
	return content, nil
}

// The replacement contains the final mentions. Only new mentions should
// notify again. The original event retains its reply or thread relation.
func (d *textDelivery) replacement(ctx context.Context, content *event.MessageEventContent) error {
	a := d.account
	prev, err := a.hi.DB.Event.GetByID(ctx, d.edit.RoomID, d.edit.EventID)
	if err != nil {
		return err
	}
	var old event.MessageEventContent
	if prev != nil {
		if prev.Sender != a.user || prev.RedactedBy != "" {
			return errTextUnavailable
		}
		if prev.LastEditRowID != 0 {
			prev.LastEditRef, err = a.hi.DB.Event.GetByRowID(ctx, prev.LastEditRowID)
			if err != nil || prev.LastEditRef == nil || prev.LastEditRef.Sender != a.user || prev.LastEditRef.RelatesTo != prev.ID {
				return errTextUnavailable
			}
		}
		if err := json.Unmarshal(prev.GetContent(), &old); err != nil {
			return err
		}
		if old.MsgType == event.MsgEmote || old.MsgType == event.MsgNotice {
			content.MsgType = old.MsgType
		}
	}
	content.SetEdit(d.edit.EventID)
	final := content.NewContent.Mentions
	for _, user := range final.UserIDs {
		if !old.Mentions.Has(user) {
			content.Mentions.UserIDs = append(content.Mentions.UserIDs, user)
		}
	}
	content.Mentions.Room = final.Room && (old.Mentions == nil || !old.Mentions.Room)
	return nil
}
