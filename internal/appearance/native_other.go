// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux && !windows

package appearance

// Native is absent when nsgo is the only source of platform appearance events.
var Native Source
