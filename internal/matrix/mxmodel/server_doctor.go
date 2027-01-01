// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

// ServerFeature is a Crychic feature a server problem affects.
type ServerFeature uint8

// ServerFindingCause is why a feature is affected.
type ServerFindingCause uint8

// ServerFindingSeverity orders findings: an unavailable feature before a
// degraded one.
type ServerFindingSeverity uint8

// ServerFinding is one likely missing feature or problem on a server.
type ServerFinding struct {
	Feature  ServerFeature
	Severity ServerFindingSeverity
	Cause    ServerFindingCause
	// Endpoint indexes the ServerInfo.Endpoints response the finding rests
	// on, or is -1 when none applies.
	Endpoint int
}

const (
	ServerFeatureCalls ServerFeature = iota + 1
	ServerFeatureSync
)

const (
	// CauseNoCallSignaling: /versions advertises no MatrixRTC.
	CauseNoCallSignaling ServerFindingCause = iota + 1
	// CauseNoCallMedia: the transports endpoint names no media service.
	CauseNoCallMedia
	// CauseNoStickyEvents: call memberships need sticky events.
	CauseNoStickyEvents
	// CauseNoDelayedEvents: a device that drops out of a call stays listed
	// until its membership expires.
	CauseNoDelayedEvents
	// CauseNoSlidingSync: sync falls back to the slower full sync.
	CauseNoSlidingSync
)

const (
	ServerFindingUnavailable ServerFindingSeverity = iota + 1
	ServerFindingDegraded
)
