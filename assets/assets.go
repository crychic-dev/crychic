// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package assets holds the artwork the binary embeds.
package assets

import (
	_ "embed"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// TrayState selects one of the tray icon variants: all read, ordinary unread
// messages, or unread highlights and invitations.
type TrayState uint8

const (
	TrayStateRead TrayState = iota
	TrayStateUnread
	TrayStateImportant
)

// Full-color tray icons for Windows, rendered at 64 px. The read variant comes
// from logo/linux/hicolor/scalable/apps/crychic.svg; the other two cut out an
// unread dot at the lower right or unread dots at both the upper left and lower
// right.
//
//go:embed logo/tray/crychic-color.png
var trayColorRead []byte

//go:embed logo/tray/crychic-color-unread.png
var trayColorUnread []byte

//go:embed logo/tray/crychic-color-important.png
var trayColorImportant []byte

// macOS menu bar template images, rendered at 36 px for the 18 pt menu bar at
// 2x from logo/tray/crychic-tray*.svg.
//
//go:embed logo/tray/crychic-tray.png
var trayTemplateRead []byte

//go:embed logo/tray/crychic-tray-unread.png
var trayTemplateUnread []byte

//go:embed logo/tray/crychic-tray-important.png
var trayTemplateImportant []byte

// Monochrome tray symbols painted with currentColor on Linux.
//
//go:embed logo/tray/crychic-tray.svg
var traySymbolReadSVG []byte

//go:embed logo/tray/crychic-tray-unread.svg
var traySymbolUnreadSVG []byte

//go:embed logo/tray/crychic-tray-important.svg
var traySymbolImportantSVG []byte

var (
	trayColorIcons    = [3][]byte{trayColorRead, trayColorUnread, trayColorImportant}
	trayTemplateIcons = [3][]byte{trayTemplateRead, trayTemplateUnread, trayTemplateImportant}
	traySymbolSVGs    = [3][]byte{traySymbolReadSVG, traySymbolUnreadSVG, traySymbolImportantSVG}
)

//go:embed logo/crychic.svg
var appLogoSVG []byte

//go:embed icons/house-solid.svg
var houseSolidSVG []byte

//go:embed icons/users-solid.svg
var usersSolidSVG []byte

// SchemeExample is the annotated color scheme template for users to copy and
// customize.
//
//go:embed schemes/example.crychic_theme.yaml
var SchemeExample []byte

type lazySVG struct {
	once sync.Once
	svg  *core.SVG
}

func (l *lazySVG) get(raw []byte) *core.SVG {
	l.once.Do(func() {
		l.svg = core.MustParseSVG(raw)
	})
	return l.svg
}

var (
	cacheAppLogo     lazySVG
	cacheHouseSolid  lazySVG
	cacheUsersSolid  lazySVG
	cacheTraySymbols [3]lazySVG
)

// AppLogo returns the full-color Crychic application logo with its rounded background.
func AppLogo() *core.SVG {
	return cacheAppLogo.get(appLogoSVG)
}

// TrayColorIcon returns the full-color tray icon for state.
func TrayColorIcon(state TrayState) []byte {
	return trayColorIcons[state]
}

// TrayTemplateIcon returns the macOS menu bar template image for state.
func TrayTemplateIcon(state TrayState) []byte {
	return trayTemplateIcons[state]
}

// TraySymbol returns the monochrome tray icon SVG for state, painted with
// currentColor.
func TraySymbol(state TrayState) *core.SVG {
	return cacheTraySymbols[state].get(traySymbolSVGs[state])
}

// HouseSolid returns the filled variant of the Home rail icon.
func HouseSolid() *core.SVG {
	return cacheHouseSolid.get(houseSolidSVG)
}

// UsersSolid returns the filled variant of the Contacts rail icon.
func UsersSolid() *core.SVG {
	return cacheUsersSolid.get(usersSolidSVG)
}
