// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"path/filepath"
)

// format.SavedName names a saved file in a toast. Platforms whose save
// dialog returns no local path, such as Android, use the suggested name.
func SavedName(path, fallback string) string {
	usable := func(name string) bool {
		return name != "" && name != "." && name != string(filepath.Separator)
	}
	if filepath.IsAbs(path) {
		if base := filepath.Base(path); usable(base) {
			return base
		}
	}
	if fallback != "" {
		if base := filepath.Base(fallback); usable(base) {
			return base
		}
	}
	return fallback
}
