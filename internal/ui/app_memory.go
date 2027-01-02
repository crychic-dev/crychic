// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/memstat"
	"crychic/internal/ui/kit"
	"crychic/internal/ui/memoryview"
)

func (a *App) collectAppMemory() memstat.AppMemory {
	var app memstat.AppMemory
	switch {
	case a.accounts != nil:
		st := a.accounts.MediaMemoryStats()
		app.MediaBytes = uint64(max(st.Bytes, 0))
		app.MediaMaxBytes = uint64(max(st.MaxBytes, 0))
		app.MediaItems = st.Items
		app.MediaMaxItems = st.MaxItems
		app.Accounts = a.accounts.AccountCount()
	case a.matrix != nil:
		st := a.matrix.MediaMemoryStats()
		app.MediaBytes = uint64(max(st.Bytes, 0))
		app.MediaMaxBytes = uint64(max(st.MaxBytes, 0))
		app.MediaItems = st.Items
		app.MediaMaxItems = st.MaxItems
		app.Accounts = 1
	}
	if a.store != nil {
		sum := a.store.MemorySummary()
		app.LoadedRooms = sum.Rooms
		app.TimelineMsgs = sum.Messages
	}
	if a.offlineRuntime != nil {
		app.HasOffline = true
		app.OfflineLoaded = a.offlineRuntime.Loaded()
	}
	return app
}

func (a *App) clearMediaMemoryCaches() {
	if a.accounts != nil {
		a.accounts.ClearMediaMemoryCaches()
		return
	}
	if a.matrix != nil {
		a.matrix.ClearMediaMemoryCache()
	}
}

func (a *App) clearRebuildableCaches() {
	a.clearMediaMemoryCaches()
	a.mediaState.clear()
}

// flushPlatformImageCache evicts unkept entries from nsgo's platform image
// caches (macOS imageload/decodedCache/canvasImages, Linux/Windows picture and
// canvas caches), then restores the budget the user set.
func (a *App) flushPlatformImageCache(cx *core.Scope) {
	if cx == nil {
		return
	}
	cx.SetImageCacheLimit(0)
	cx.SetImageCacheLimit(imageCacheBytes(a.memoryCacheMB.GetUntracked()))
}

func imageCacheBytes(mb int) int64 { return int64(mb) << 20 }

func (a *App) handleMemoryPressure(level core.MemoryPressure) {
	a.clearRebuildableCaches()
	if rt := a.offlineRuntime; level == core.MemoryPressureCritical && rt != nil {
		a.runRootOp(kit.ScopedOpOptions{Work: func(context.Context) error {
			rt.Reset()
			return nil
		}})
	}
}

func (a *App) memoryHost() memoryview.Host {
	return memoryview.Host{
		AppMemory: a.collectAppMemory,
		ClearCaches: func(cx *core.Scope) {
			a.clearRebuildableCaches()
			a.flushPlatformImageCache(cx)
		},
		LimitMB: func() float64 {
			if a.memoryLimitEnabled != nil && a.memoryLimitEnabled.Get() && a.memoryLimitMB != nil {
				return float64(a.memoryLimitMB.Get())
			}
			return 0
		},
		Toast: func(text string) { a.showToast(text) },
	}
}
