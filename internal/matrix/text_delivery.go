// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"go.mau.fi/gomuks/pkg/hicli/database"
	"go.mau.fi/util/jsontime"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"pingwink/internal/state"
)

var errTextUnavailable = errors.New("message or posting permission unavailable")

// TextDelivery binds one logical send. A retry uses the original request,
// not the current editor, current room or a newly generated transaction.
func (a *SignIn) TextDelivery(view *state.TimelineView, text string, formatted bool, reply state.ReplyRef, edit state.EditRef) func(context.Context, *state.TimelineView, state.TimelineStream) error {
	d := &textDelivery{account: a, origin: view, text: strings.TrimSpace(text), formatted: formatted, reply: reply, edit: edit}
	return d.send
}

type textDelivery struct {
	account   *SignIn
	origin    *state.TimelineView
	text      string
	formatted bool
	reply     state.ReplyRef
	edit      state.EditRef

	busy      atomic.Bool
	confirmed bool
	echo      *database.Event
}

// Check the effective power for both the intended message and the event
// that will be sent. Missing local authority is not permission.
func (d *textDelivery) authorize(ctx context.Context, view *state.TimelineView, stream state.TimelineStream) (*database.Room, error) {
	a := d.account
	if ctx.Err() != nil || !a.Current() || !d.origin.SameMembership(view) || !view.Current(stream) {
		return nil, context.Canceled
	}
	store := a.hi.ClientStore
	if store == nil || a.hi.DB == nil {
		return nil, errTextUnavailable
	}
	member, err := store.GetMember(ctx, stream.Room, a.user)
	if err != nil || member == nil || member.Membership != event.MembershipJoin {
		return nil, errTextUnavailable
	}
	room, err := a.hi.DB.Room.Get(ctx, stream.Room)
	if err != nil || room == nil || room.Tombstone != nil {
		return nil, errTextUnavailable
	}
	encrypted := room.EncryptionEvent != nil
	if encrypted && (room.EncryptionEvent.Algorithm != id.AlgorithmMegolmV1 || a.hi.Crypto == nil) {
		return nil, errTextUnavailable
	}
	if d.echo != nil && (d.echo.Type == event.EventEncrypted.Type) != encrypted {
		return nil, errTextUnavailable
	}
	pl, err := store.GetPowerLevels(ctx, stream.Room)
	if err != nil || pl == nil {
		return nil, errTextUnavailable
	}
	level := pl.GetUserLevel(a.user)
	if level < pl.GetEventLevel(event.EventMessage) || encrypted && level < pl.GetEventLevel(event.EventEncrypted) {
		return nil, errTextUnavailable
	}
	var allowed bool
	a.service.store.WithRLock(func(st *state.Store) {
		o := historyOrigin{a, view, stream}
		a.service.mu.Lock()
		current := o.currentLocked(st)
		a.service.mu.Unlock()
		if current {
			r := st.Rooms[stream.Room]
			allowed = !r.IsServerNotice && r.IsEncrypted == encrypted && d.validRelation(st, stream.TimelineTarget)
		}
	})
	if !allowed || ctx.Err() != nil {
		return nil, errTextUnavailable
	}
	return room, nil
}

func (d *textDelivery) send(parent context.Context, view *state.TimelineView, stream state.TimelineStream) error {
	if !d.busy.CompareAndSwap(false, true) {
		return errTextUnavailable
	}
	defer d.busy.Store(false)
	a := d.account
	if d.confirmed || d.text == "" || !a.Current() {
		return errTextUnavailable
	}
	ctx, cancel := context.WithCancel(mautrix.WithMaxRetries(parent, 0))
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()

	if d.echo == nil {
		room, err := d.authorize(ctx, view, stream)
		if err != nil {
			return err
		}
		if err = d.prepare(ctx, room, stream.TimelineTarget); err != nil {
			return err
		}
	}
	// Pack resolution and encryption can both outlive the opening view.
	if _, err := d.authorize(ctx, view, stream); err != nil {
		return err
	}
	ev := d.echo
	typ := event.Type{Type: ev.Type, Class: event.MessageEventType}
	resp, err := a.client.SendMessageEvent(ctx, stream.Room, typ, ev.Content, mautrix.ReqSendEvent{
		TransactionID: ev.TransactionID, DontEncrypt: true, // already sealed by hicli when required
	})
	if err != nil {
		return err
	}
	if resp == nil || !realEvent(resp.EventID) {
		return errTextUnavailable
	}
	d.confirmed = true
	ev.ID = resp.EventID
	if !a.Current() || ctx.Err() != nil {
		return context.Canceled
	}
	d.publish(ctx, stream.TimelineTarget)
	return nil
}

func (d *textDelivery) prepare(ctx context.Context, room *database.Room, target state.TimelineTarget) error {
	a := d.account
	content, err := d.content(ctx, target)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(content)
	if err != nil {
		return err
	}
	ev := &database.Event{RoomID: target.Room, Sender: a.user, Type: event.EventMessage.Type,
		TransactionID: "hicli-" + a.client.TxnID(), Timestamp: jsontime.UnixMilliNow(), Content: raw}
	ev.RelatesTo, ev.RelationType = database.GetRelatesToFromBytes(raw)
	if room.EncryptionEvent != nil {
		sealed, err := a.hi.Encrypt(ctx, room, event.EventMessage, ev.Content)
		if err != nil {
			return err
		}
		if sealed == nil || sealed.Algorithm != id.AlgorithmMegolmV1 || len(sealed.MegolmCiphertext) == 0 || sealed.SessionID == "" {
			return errTextUnavailable
		}
		ev.Decrypted, ev.DecryptedType = ev.Content, ev.Type
		ev.Type, ev.MegolmSessionID = event.EventEncrypted.Type, sealed.SessionID
		ev.Content, err = json.Marshal(sealed)
		if err != nil {
			return err
		}
	}
	d.echo = ev
	return nil
}

// Sync owns durable history and may already have delivered richer data.
// Only project a missing confirmation or an unchanged edit target.
func (d *textDelivery) publish(ctx context.Context, target state.TimelineTarget) {
	a := d.account
	s := a.service
	ev := d.echo
	var msg *state.Message
	ec, editing := extractEditNewContent(ev)
	if !editing {
		src := eventSource{service: s, client: a.hi, batch: newEventLRU(1)}
		msg = src.message(ctx, ev)
		if msg == nil {
			return
		}
		if d.reply.EventID != "" {
			reply := d.reply
			msg.ReplyTo = &reply
		}
	}
	var changed bool
	s.store.WithLock(func(st *state.Store) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if ctx.Err() != nil || !a.verifiedLocked(st) || !d.origin.JoinedLocked(st) {
			return
		}
		if editing {
			changed = st.ForEachRoomTimelineLocked(target.Room, func(list []*state.Message) bool {
				i := state.MessageIndexInSlice(list, d.edit.EventID)
				if i < 0 || !d.editable(list[i], target) {
					return false
				}
				ec.applyTo(list[i])
				list[i].IsEdited, list[i].EditedAt = true, time.Now()
				return true
			})
		} else {
			list := st.Timelines[target.Room]
			if target.Thread != "" {
				tt := st.ThreadTimelines[target.Room]
				if tt == nil || tt.RootID != target.Thread {
					return
				}
				list = tt.Messages
			}
			if state.MessageIndexInSlice(list, ev.ID) >= 0 {
				return
			}
			st.UpsertMessageLocked(target.Room, msg)
			changed = true
		}
		if changed && target.Thread == "" {
			updateRoomPreviewFromTimelineLocked(st, target.Room)
		}
	})
	if changed {
		s.notify()
	}
}
