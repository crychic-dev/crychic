// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package kit

import (
	"net/url"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// SafeExternalURL reports whether rawURL may be opened outside the app:
// its scheme is one the Matrix spec allows in message links.
func SafeExternalURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "ftp", "mailto", "magnet":
		return true
	default:
		return false
	}
}

func TextPt(windowScale float32, base core.Points, textScale float32) core.Points {
	return ScalePt(ScalePt(base, windowScale), textScale)
}

func HeadingStyle(windowScale float32, level int, textScale float32, muted core.Color) core.Style {
	style := core.Style{FontWeight: core.FontWeightSemibold}
	size, height := core.Points(14), core.Points(21)
	switch level {
	case 1:
		size, height, style.FontWeight = 19, 25, core.FontWeightBold
	case 2:
		size, height, style.FontWeight = 17, 23, core.FontWeightBold
	case 3:
		size, height = 15.5, 22
	case 4:
		size = 14.5
	case 6:
		style.Color = muted
	}
	style.FontSize, style.LineHeight = TextPt(windowScale, size, textScale), TextPt(windowScale, height, textScale)
	return style
}
