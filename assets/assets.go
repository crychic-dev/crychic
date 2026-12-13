// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package assets contains the Pingwink desktop artwork.
package assets

import _ "embed"

//go:embed logo/tray/pingwink-color.png
var TrayIcon []byte

//go:embed logo/tray/pingwink-tray.png
var TrayTemplate []byte

//go:embed logo/pingwink.png
var AppLogo []byte
