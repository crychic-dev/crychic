// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package presence

import (
	"context"
	"maps"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"crychic/internal/hicli"
)

const (
	typingTimeout        = 15 * time.Second
	typingRequestTimeout = 5 * time.Second
)

// TypingSource identifies one composer within a room. The zero value belongs to SetTyping.
type TypingSource struct {
	PaneID string
	Thread id.EventID
}

type typingUpdate struct {
	ctx     context.Context
	timeout time.Duration
}

type typingRoom struct {
	sources    map[TypingSource]bool
	pending    []typingUpdate
	advertised bool
	wake       chan struct{}
	done       chan struct{}
}

func (s *Presence) SetTyping(ctx context.Context, roomID id.RoomID, typing bool) {
	s.SetTypingSource(ctx, roomID, TypingSource{}, typing)
}

// SetTypingSource starts or stops one composer. Repeated keystrokes do not
// change its share of the room's typing notification.
func (s *Presence) SetTypingSource(ctx context.Context, roomID id.RoomID, source TypingSource, typing bool) {
	if s == nil || roomID == "" {
		return
	}
	s.typingMu.Lock()
	defer s.typingMu.Unlock()
	r := s.typingRooms[roomID]
	if !typing {
		if r != nil && r.sources[source] {
			delete(r.sources, source)
			if len(r.sources) == 0 {
				r.queue(ctx, 0)
			}
		}
		return
	}
	if s.typingStopped || s.host.SessionEnded() || ctx.Err() != nil || (r != nil && r.sources[source]) {
		return
	}
	client := s.client()
	if client == nil || !client.IsLoggedIn() || s.prefs().Get().DisableTypingNotifications || (s.store != nil && s.store.IsLeftRoom(roomID)) {
		return
	}
	if r == nil {
		r = &typingRoom{sources: make(map[TypingSource]bool), wake: make(chan struct{}, 1), done: make(chan struct{})}
		s.typingRooms[roomID] = r
		go s.sendTyping(client, roomID, r)
	}
	r.sources[source] = true
	if len(r.sources) == 1 {
		r.queue(ctx, typingTimeout)
	}
}

func (r *typingRoom) queue(ctx context.Context, timeout time.Duration) {
	r.pending = append(r.pending, typingUpdate{ctx, timeout})
	r.signal()
}

func (r *typingRoom) signal() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// One worker owns the wire until the last stop completes. A restart during
// that PUT must join this same queue, not start a second worker.
func (s *Presence) sendTyping(client *hicli.HiClient, roomID id.RoomID, r *typingRoom) {
	var renew time.Time
	for {
		s.typingMu.Lock()
		var next typingUpdate
		switch {
		case len(r.pending) > 0:
			next, r.pending = r.pending[0], r.pending[1:]
		case len(r.sources) == 0:
			delete(s.typingRooms, roomID)
			close(r.done)
			s.typingMu.Unlock()
			return
		case time.Now().Before(renew):
			s.typingMu.Unlock()
			select {
			case <-r.wake:
			case <-time.After(time.Until(renew)):
			}
			continue
		default:
			next = typingUpdate{context.Background(), typingTimeout}
		}
		r.advertised = next.timeout > 0
		s.typingMu.Unlock()

		renew = time.Now().Add(typingTimeout - typingRequestTimeout)
		ctx, cancel := context.WithTimeout(mautrix.WithMaxRetries(next.ctx, 0), typingRequestTimeout)
		_ = client.SetTyping(ctx, roomID, next.timeout)
		cancel()
	}
}

// ReleasePane releases the room and thread composers of a hidden or closed pane.
func (s *Presence) ReleasePane(roomID id.RoomID, paneID string) {
	if s == nil {
		return
	}
	s.typingMu.Lock()
	defer s.typingMu.Unlock()
	if r := s.typingRooms[roomID]; r != nil && len(r.sources) > 0 {
		maps.DeleteFunc(r.sources, func(src TypingSource, _ bool) bool { return src.PaneID == paneID })
		if len(r.sources) == 0 {
			r.queue(context.Background(), 0)
		}
	}
}

func (r *typingRoom) reset(stop bool) {
	clear(r.sources)
	r.pending = nil
	if stop && r.advertised {
		r.queue(context.Background(), 0)
	} else {
		r.signal()
	}
}

// ClearTyping drops queued starts when typing notifications are disabled.
func (s *Presence) ClearTyping() {
	s.typingMu.Lock()
	defer s.typingMu.Unlock()
	for _, r := range s.typingRooms {
		r.reset(true)
	}
}

// Finish the final PUTs before the account client is closed or replaced.
func (s *Presence) stopTyping() {
	s.typingMu.Lock()
	s.typingStopped = true
	var waits []chan struct{}
	for _, r := range s.typingRooms {
		r.reset(true)
		waits = append(waits, r.done)
	}
	s.typingMu.Unlock()
	for _, done := range waits {
		<-done
	}
}

// ResetTyping forgets the advertised typing without telling the server.
func (s *Presence) ResetTyping() {
	s.typingMu.Lock()
	defer s.typingMu.Unlock()
	for _, r := range s.typingRooms {
		r.reset(false)
	}
}

// LeaveRooms forgets typing only in rooms we left.
func (s *Presence) LeaveRooms(rooms []id.RoomID) {
	s.typingMu.Lock()
	defer s.typingMu.Unlock()
	for _, roomID := range rooms {
		if r := s.typingRooms[roomID]; r != nil {
			r.reset(false)
		}
	}
}
