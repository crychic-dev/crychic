// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"crychic/internal/matrix/lru"
	"crychic/internal/matrix/mxmedia"
)

// memPool is one strictly bounded LRU of media in memory. Callers hold
// Manager.mu.
type memPool struct {
	cache *lru.Cache[string, *mxmedia.Image]
}

func newMemPool(maxItems int, maxBytes int64) memPool {
	return memPool{cache: lru.NewBytes[string, *mxmedia.Image](maxItems, maxBytes)}
}

// get returns the entry under key and promotes it.
func (p *memPool) get(key string) *mxmedia.Image {
	mi, _ := p.cache.Get(key)
	return mi
}

func (p *memPool) put(key string, mi *mxmedia.Image, size int64) {
	p.cache.Put(key, mi, size)
}

func (p *memPool) reset() {
	p.cache.Clear()
}

// memGetLocked looks key up in L1.
func (m *Manager) memGetLocked(key string) *mxmedia.Image {
	return m.mem.get(key)
}

func (m *Manager) storeMem(key string, mi *mxmedia.Image) {
	size := memBytes(mi)
	if size <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.failed, key)
	delete(m.failAttempts, key)
	m.mem.put(key, mi, size)
}

// MemoryStats returns a snapshot of L1 media cache usage and limits.
func (m *Manager) MemoryStats() mxmedia.MemoryStats {
	if m == nil || m.mem.cache == nil {
		return mxmedia.MemoryStats{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, maxItems, bytes, maxBytes := m.mem.cache.Stats()
	return mxmedia.MemoryStats{
		Bytes:    bytes,
		MaxBytes: maxBytes,
		Items:    items,
		MaxItems: maxItems,
	}
}

// ClearMemoryCache drops every entry from L1 memory without touching L2 disk.
func (m *Manager) ClearMemoryCache() {
	if m == nil || m.mem.cache == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mem.reset()
}

// SetMemoryLimits bounds L1 to maxItems entries and maxBytes bytes,
// dropping the least recently used entries over them.
func (m *Manager) SetMemoryLimits(maxItems int, maxBytes int64) {
	if m == nil || maxItems <= 0 || maxBytes <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mem.cache.SetLimits(maxItems, maxBytes)
}
