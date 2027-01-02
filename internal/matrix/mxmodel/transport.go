// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import "errors"

// RTCAPI is the MatrixRTC dialect the homeserver speaks.
type RTCAPI uint8

const (
	RTCUnsupported RTCAPI = iota
	// RTCUnstable is MSC4143 under its unstable identifiers.
	RTCUnstable
	// RTCStable is MSC4143 under its stable identifiers.
	RTCStable
)

// RTCFeature is a homeserver feature that calls depend on.
type RTCFeature uint8

const (
	RTCFeatureMatrixRTC RTCFeature = iota + 1
	RTCFeatureStickyEvents
)

// RTCSupport says whether calls work on this account and what is missing.
type RTCSupport struct {
	API     RTCAPI
	Delayed DelayedSupport
	// Missing lists the absent features, in RTCFeature order.
	Missing []RTCFeature
}

// Available reports whether nothing a call needs is missing, apart from an SFU.
func (r RTCSupport) Available() bool { return len(r.Missing) == 0 }

// ErrRTCUnsupported means the homeserver lacks a feature calls need.
var ErrRTCUnsupported = errors.New("this homeserver does not support calls")

// ErrNoRTCTransport means the homeserver offers no SFU to publish on.
var ErrNoRTCTransport = errors.New("this homeserver does not offer a call server")
