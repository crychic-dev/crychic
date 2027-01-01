// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

type HomeserverTLSStatus uint8

const (
	HomeserverTLSUnknown HomeserverTLSStatus = iota
	HomeserverPlainHTTP
	HomeserverTLSUnconfirmed
	HomeserverTLSVerified
	HomeserverTLSCertificateError
)
