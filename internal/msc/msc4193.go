// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package msc

import "crychic/internal/spec"

var MSC4193 = register(Proposal{Number: 4193, Title: "Spoilers on Media", Status: Open}).amends(spec.InstantMessaging)

var (
	MediaSpoiler       = MSC4193.define(Name{Stable: "m.spoiler", Unstable: "page.codeberg.everypizza.msc4193.spoiler", Write: WriteUnstable})
	MediaSpoilerReason = MSC4193.define(Name{Unstable: "page.codeberg.everypizza.msc4193.spoiler.reason"})
)
