// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestWinRTDelegateLifetime(t *testing.T) {
	c := make(chan struct{}, 1)
	h := newSettingsHandler(c)
	if h == 0 {
		t.Fatal("delegate allocation failed")
	}
	var out uintptr
	if queryHandler(h, &handlerIID, &out) != 0 || out != h {
		t.Fatal("handler interface missing")
	}
	if releaseHandler(out) != 1 {
		t.Fatal("incorrect reference count")
	}
	invokeHandler(h, 0, 0)
	invokeHandler(h, 0, 0)
	if len(c) != 1 {
		t.Fatal("events were not coalesced")
	}
	if releaseHandler(h) != 0 {
		t.Fatal("delegate survived final release")
	}
	if _, ok := settingsHandlers.Load(h); ok {
		t.Fatal("callback still registered")
	}
}

func TestLiveWindowsAppearance(t *testing.T) {
	if os.Getenv("PINGWINK_TEST_DESKTOP_WINDOWS") != "1" {
		t.Skip("opt in on a Windows desktop")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var got Snapshot
	Native(ctx, func(s Snapshot) { got = s; cancel() })
	if got.Accent == 0 || got.Dark == Unknown {
		t.Fatal("no native colors or polarity")
	}
	t.Logf("WinRT accent=%08x dark=%d reduced transparency=%d", uint32(got.Accent), got.Dark, got.ReduceTransparency)
}
