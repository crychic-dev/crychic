// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestSubscriptionCoalescesAndDropsLateEvents(t *testing.T) {
	var applied []Snapshot
	queue := make(chan func(), 8)
	ready := make(chan func(Snapshot))
	done := make(chan struct{})
	stop := Subscribe(func(ctx context.Context, send func(Snapshot)) {
		ready <- send
		<-ctx.Done()
		send(Snapshot{Dark: On})
		close(done)
	}, func(fn func()) { queue <- fn }, func(s Snapshot) { applied = append(applied, s) })
	defer stop()
	send := <-ready
	for i := range 300 {
		send(Snapshot{Accent: core.RGB(uint32(i))})
	}
	last := Snapshot{Dark: Off, Accent: core.RGB(0)}
	send(last)
	if len(queue) != 1 {
		t.Fatalf("burst queued %d updates", len(queue))
	}
	(<-queue)()
	if len(applied) != 1 || applied[0] != last {
		t.Fatalf("delivered %v", applied)
	}
	send(last)
	if len(queue) != 0 {
		t.Fatal("duplicated last delivery")
	}
	send(Snapshot{})
	(<-queue)()
	if applied[1] != (Snapshot{}) {
		t.Fatal("lost unavailable signal")
	}
	send(last)
	stop()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("source did not stop")
	}
	(<-queue)()
	if len(applied) != 2 || len(queue) != 0 {
		t.Fatal("queued or late event survived unsubscribe")
	}
}
