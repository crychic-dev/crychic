// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestPortalReadAllVariants(t *testing.T) {
	a := loadPortal()
	if a == nil {
		t.Skip("GIO unavailable")
	}
	for _, tc := range []struct {
		data string
		want Snapshot
	}{
		{`({'org.freedesktop.appearance': {'color-scheme': <uint32 1>, 'contrast': <uint32 1>, 'accent-color': <(0.0, 0.5, 1.0)>}},)`, Snapshot{Dark: On, HighContrast: On, Accent: core.RGB(0x0080ff)}},
		{`({'org.freedesktop.appearance': {'color-scheme': <uint32 2>, 'contrast': <uint32 0>, 'accent-color': <(0.0, 0.0, 0.0)>}},)`, Snapshot{Dark: Off, HighContrast: NoPreference, Accent: core.RGB(0)}},
		{`({'org.freedesktop.appearance': {'color-scheme': <uint32 0>, 'reduced-motion': <uint32 1>}},)`, Snapshot{Dark: NoPreference, ReduceMotion: On}},
		{`({'org.freedesktop.appearance': {'color-scheme': <uint32 3>, 'contrast': <uint32 7>, 'reduced-motion': <uint32 0>}},)`, Snapshot{Dark: NoPreference, HighContrast: NoPreference, ReduceMotion: NoPreference}},
		{`({'org.freedesktop.appearance': {'contrast': <'bad'>, 'reduced-motion': <true>}},)`, Snapshot{}},
		{`({'org.freedesktop.appearance': {'color-scheme': <'wrong-type'>, 'accent-color': <(-1.0, -1.0, -1.0)>}},)`, Snapshot{}},
		{`(@a{sa{sv}} {},)`, Snapshot{}},
	} {
		v := a.parse(0, tc.data, 0, 0, 0)
		if v == 0 {
			t.Fatalf("invalid fixture: %s", tc.data)
		}
		got := a.decode(v)
		a.unref(v)
		if got != tc.want {
			t.Errorf("got %+v, want %+v", got, tc.want)
		}
	}
}

func TestLivePortalAppearance(t *testing.T) {
	if os.Getenv("PINGWINK_TEST_DESKTOP_PORTAL") != "1" {
		t.Skip("opt in on a desktop session")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	values := make(chan Snapshot, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Native(ctx, func(s Snapshot) {
			select {
			case values <- s:
			case <-ctx.Done():
			}
		})
	}()
	select {
	case s := <-values:
		if os.Getenv("PINGWINK_TEST_PORTAL_ABSENT") == "1" && s != (Snapshot{}) {
			t.Fatal("expected unknown facts without a portal owner")
		}
		t.Logf("desktop appearance: dark=%d contrast=%d accent=%08x", s.Dark, s.HighContrast, uint32(s.Accent))
	case <-done:
		t.Fatal("no desktop bus or GIO")
	case <-ctx.Done():
		t.Fatal("no initial snapshot")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("watcher did not release the context")
	}
}
