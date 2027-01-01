// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"time"

	"crychic/internal/connstate"
)

// NetStatus is a snapshot of the connection for the status pane.
type NetStatus struct {
	State     connstate.State
	Problem   connstate.Problem
	NextRetry time.Time
	// RetryWait is the whole wait NextRetry ends.
	RetryWait time.Duration
	TLS       HomeserverTLSStatus

	// Latency is the smoothed round trip in milliseconds, 0 before the
	// first measurement.
	Latency float64
	RxRate  float64
	TxRate  float64
	RxTotal int64
	TxTotal int64
	// The last minute, oldest first, one point per second.
	LatencyHistory []float64
	RxHistory      []float64
	TxHistory      []float64

	CatchUpRooms int
}
