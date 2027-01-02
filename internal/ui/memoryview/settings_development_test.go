// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package memoryview

import (
	"testing"

	"crychic/internal/memstat"
)

func TestMemoryHistoryFixedLengthAndSteppedCeiling(t *testing.T) {
	t.Parallel()
	const mb = 1 << 20
	h := newMemoryHistory(memstat.Snapshot{
		Breakdown: memstat.Breakdown{Total: 100 * mb},
		Runtime:   memstat.RuntimeMemory{HeapObjects: 40 * mb},
	})
	if len(h.totalMB) != memoryHistoryCap || len(h.heapMB) != memoryHistoryCap {
		t.Fatalf("initial history lengths = (%d, %d), want %d", len(h.totalMB), len(h.heapMB), memoryHistoryCap)
	}
	h = h.withSample(memstat.Snapshot{
		Breakdown: memstat.Breakdown{Total: 105 * mb},
		Runtime:   memstat.RuntimeMemory{HeapObjects: 42 * mb},
	})
	if len(h.totalMB) != memoryHistoryCap || h.totalMB[memoryHistoryCap-1] != 105 || h.totalMB[0] != 100 {
		t.Fatalf("shifted history = len:%d first:%v last:%v", len(h.totalMB), h.totalMB[0], h.totalMB[memoryHistoryCap-1])
	}
	if got := memoryCeilingMB(100, 0); got != 128 {
		t.Fatalf("memoryCeilingMB(100, 0) = %v, want 128", got)
	}
	if got := memoryCeilingMB(105, 0); got != 128 {
		t.Fatalf("memoryCeilingMB(105, 0) = %v, want 128 (stable across minor jitter)", got)
	}
	if got := memoryCeilingMB(140, 256); got != 384 {
		t.Fatalf("memoryCeilingMB(140, 256) = %v, want 384 (includes soft limit headroom)", got)
	}
}
