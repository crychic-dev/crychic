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
