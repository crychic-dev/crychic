// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mxmodel holds the plain values that cross between the interface and
// the Matrix service, and the pure functions over them. It must stay free of
// databases, network clients and live objects, because a build can run the two
// sides in different threads.
package mxmodel
