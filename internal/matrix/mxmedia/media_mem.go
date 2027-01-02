// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmedia

// MemoryStats reports current usage and limits of the in-memory L1
// media cache.
type MemoryStats struct {
	Bytes    int64
	MaxBytes int64
	Items    int
	MaxItems int
}
