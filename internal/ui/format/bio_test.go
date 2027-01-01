// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"

	"crychic/internal/locales"
	"crychic/internal/matrix"
)

func TestBioErrorI18n(t *testing.T) {
	en := locales.In("en")
	zh := locales.In("zh-Hans")
	if got := MatrixError(en, matrix.ErrBioUnsupported); got != en.ErrBioUnsupported() {
		t.Fatalf("en unsupported bio err = %q, want %q", got, en.ErrBioUnsupported())
	}
	if got := MatrixError(zh, matrix.ErrBioUnsupported); got != zh.ErrBioUnsupported() {
		t.Fatalf("zh unsupported bio err = %q, want %q", got, zh.ErrBioUnsupported())
	}
}
