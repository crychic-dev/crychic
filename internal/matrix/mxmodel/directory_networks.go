// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// DirectoryNetworkFilter picks the networks a room directory search lists:
// Matrix rooms alone when zero, every network with All, or the one bridged
// network InstanceID names.
type DirectoryNetworkFilter struct {
	All        bool
	InstanceID string
	// Protocol is the bridge behind InstanceID, which can look up remote
	// rooms by name.
	Protocol string
}
