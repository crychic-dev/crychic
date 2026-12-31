// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package msc

import "crychic/internal/spec"

var MSC2448 = register(Proposal{Number: 2448, Title: "Using BlurHash as a Placeholder for Matrix Media", Status: Open}).amends(spec.InstantMessaging)

var BlurHash = MSC2448.define(Name{Stable: "blurhash", Unstable: "xyz.amorgan.blurhash"})
