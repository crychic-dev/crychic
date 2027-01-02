// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

// storageSize formats a byte count, as 0 B for nothing.
func StorageSize(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	return ByteSize(n)
}
