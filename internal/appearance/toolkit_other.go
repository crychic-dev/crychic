// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux && !darwin

package appearance

// WatchToolkit has no GTK subscription outside Linux.
func WatchToolkit(func(func()), func(Snapshot)) func() { return func() {} }
