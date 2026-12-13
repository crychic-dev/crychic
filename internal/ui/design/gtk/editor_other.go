// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package gtk

import "github.com/nsgo-dev/nsgo/core"

func EnableNativeEditors(*core.Scope)     {}
func bindEditor(*core.Scope, *core.Input) {}
