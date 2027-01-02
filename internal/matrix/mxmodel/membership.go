// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"fmt"
)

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

var (
	// ErrCallsNotEnabled means the room has no open call slot and this user may not open one.
	ErrCallsNotEnabled = errors.New("calls are not turned on in this room")
	// ErrAlreadyInCall means this account is already in a call.
	ErrAlreadyInCall = errors.New("already in a call")
	// ErrDirectCallsDisabled means no call server is available and peer-to-peer calls are disallowed for this room.
	ErrDirectCallsDisabled = errors.New("direct calls are disabled for this room")
	// ErrDirectCallRelayUnavailable means relay-only direct calls are enabled, but the homeserver returned no TURN servers.
	ErrDirectCallRelayUnavailable = errors.New("homeserver offers no relay server for direct calls")
)

// RTCUnavailableError says which homeserver features calls are missing.
type RTCUnavailableError struct{ Missing []RTCFeature }

func (e *RTCUnavailableError) Error() string {
	return fmt.Sprintf("this homeserver does not support calls (missing %v)", e.Missing)
}

func (e *RTCUnavailableError) Unwrap() error { return ErrRTCUnsupported }

// CallSFU is a LiveKit SFU and the homeserver that issues tokens for it.
type CallSFU struct {
	URL        string
	ServerName string
}

// Leave reason codes from MSC4196, beside MatrixRTC's event.RTCLeaveCode*.
const (
	LeaveReasonTransportError = "transport_error"
	LeaveReasonMediaError     = "media_error"
)

// CallTokenError is a failed request for a call server token.
type CallTokenError struct {
	// Issuer is the homeserver asked for the token.
	Issuer string
	Err    error
}

func (e *CallTokenError) Error() string { return "call token from " + e.Issuer + ": " + e.Err.Error() }

func (e *CallTokenError) Unwrap() error { return e.Err }
