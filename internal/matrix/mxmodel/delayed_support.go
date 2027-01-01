// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"
)

// DelayedAPI is the dialect of MSC4140 delayed events a homeserver speaks.
type DelayedAPI uint8

const (
	// DelayedUnsupported means the homeserver cannot schedule events,
	// or has turned the feature off.
	DelayedUnsupported DelayedAPI = iota
	// DelayedLegacy is the draft MSC4140 that predates its acceptance:
	// a delay query parameter on the send endpoint, the management action in
	// the request body, and no capability.
	DelayedLegacy
	// DelayedUnstable is the accepted MSC4140 under its unstable prefix.
	DelayedUnstable
	// DelayedStable is the accepted MSC4140 on its stable endpoints.
	DelayedStable
)

// DelayedSupport is whether, and within which limits, the homeserver
// lets this account schedule events to be sent later.
type DelayedSupport struct {
	API DelayedAPI
	// MaxDelay is the longest delay the server accepts, or 0 when the
	// server does not say (legacy servers).
	MaxDelay time.Duration
	// MaxScheduled is how many events the account may have scheduled at
	// once, or 0 when the server does not say (legacy servers).
	MaxScheduled int
}

// Available reports whether events can be scheduled at all.
func (d DelayedSupport) Available() bool {
	return d.API != DelayedUnsupported
}

// AllowsDelay reports whether a delay of d is within the server's limit.
func (d DelayedSupport) AllowsDelay(delay time.Duration) bool {
	if !d.Available() || delay <= 0 {
		return false
	}
	return d.MaxDelay == 0 || delay <= d.MaxDelay
}
