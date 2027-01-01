// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// CallRoute chooses how a single call connects, overriding account defaults when set.
type CallRoute uint8

const (
	CallRouteDefault CallRoute = iota
	// CallRouteServer forces connecting through a call server (SFU) only.
	CallRouteServer
	// CallRouteDirect forces a direct peer-to-peer full mesh connection.
	CallRouteDirect
	// CallRouteRelayed forces a peer-to-peer full mesh connection through TURN relays.
	CallRouteRelayed
)
