// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package matrix

import (
	"context"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"crychic/internal/hicli/database"
)

type receiptKey struct {
	room   id.RoomID
	thread string
	typ    event.ReceiptType
}

// One worker per key. Pending callers share the result of the furthest
// requested receipt, including synchronous mark-room/space-read actions.
type receiptStream struct {
	sent             roomReadEvent
	current, pending *receiptJob
}

type receiptJob struct {
	target roomReadEvent
	send   func() error
	done   chan struct{}
	err    error
}

func (j *receiptJob) wait(ctx context.Context) error {
	if j == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-j.done:
		return j.err
	}
}

func (e roomReadEvent) covers(other roomReadEvent) bool {
	if e.id == other.id {
		return true
	}
	if !e.pos.IsZero() && !other.pos.IsZero() {
		return !e.pos.Before(other.pos)
	}
	return !other.timestamp.IsZero() && e.timestamp.After(other.timestamp)
}

func (t *timeline) queueReceipt(key receiptKey, target roomReadEvent, send func() error) *receiptJob {
	t.lock()
	defer t.mu.Unlock()
	stream := t.receipts[key]
	if stream == nil {
		stream = &receiptStream{}
		t.receipts[key] = stream
	}
	if stream.sent.covers(target) {
		return nil
	}
	if stream.current != nil && stream.current.target.covers(target) {
		return stream.current
	}
	if pending := stream.pending; pending != nil {
		if !pending.target.covers(target) {
			pending.target, pending.send = target, send
		}
		return pending
	}
	job := &receiptJob{target: target, send: send, done: make(chan struct{})}
	if stream.current == nil {
		stream.current = job
		go t.sendReceipts(key, stream, job)
	} else {
		stream.pending = job
	}
	return job
}

func (t *timeline) sendReceipts(key receiptKey, stream *receiptStream, job *receiptJob) {
	for job != nil {
		err := job.send()
		t.mu.Lock()
		if err == nil {
			stream.sent = job.target
		}
		job.err = err
		close(job.done)
		stream.current, stream.pending = stream.pending, nil
		job = stream.current
		if job == nil && stream.sent.id == "" && t.receipts[key] == stream {
			delete(t.receipts, key)
		}
		t.mu.Unlock()
	}
}

func (s *receiptStream) remapRanks(ranks map[int64]int64) {
	s.sent.pos = database.RemapTimelinePos(s.sent.pos, ranks)
	for _, job := range []*receiptJob{s.current, s.pending} {
		if job != nil {
			job.target.pos = database.RemapTimelinePos(job.target.pos, ranks)
		}
	}
}

func (t *timeline) discardReceipts() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, stream := range t.receipts {
		t.forgetReceiptsLocked(key, stream)
	}
}

func (t *timeline) forgetReceiptsLocked(key receiptKey, stream *receiptStream) {
	if pending := stream.pending; pending != nil {
		pending.err = context.Canceled
		close(pending.done)
		stream.pending = nil
	}
	delete(t.receipts, key)
}
