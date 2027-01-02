// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/config"
	"crychic/internal/netproxy"
)

// platformOverrides replaces parts of the platform that tests cannot use as they
// are. What the backend answers is replaced through App.matrix instead.
type platformOverrides struct {
	// nfcSupportedOverride replaces nfc.Supported in UI tests.
	nfcSupportedOverride func(*core.Scope) bool
	systemFontsLoader    func() []core.SystemFontFamily
	testProxyConnFn      func(ctx context.Context, prefs config.ProxyPrefs, password, targetURL string) netproxy.TestResult
	// audioOutputFn replaces audio.NewOutput in headless tests where pull
	// PCM output is unavailable.
	audioOutputFn          func(cx *core.Scope, cfg audio.OutputConfig) (audioOutput, error)
	detectSystemTimeZoneFn func() string
	nowFn                  func() time.Time
	pickFileFn             func(done func([]core.File, error))
	registerAvailDebounce  time.Duration
}
