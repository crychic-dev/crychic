// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strings"
	"testing"
	"time"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmodel"
)

func TestFormatUserLocalTimeAndErrorI18n(t *testing.T) {
	en := locales.In("en")
	zh := locales.In("zh-Hans")

	// 2026-06-15 10:30 UTC -> same calendar day in Tokyo (19:30 UTC+9).
	sameDayNow := time.Date(2026, time.June, 15, 10, 30, 0, 0, time.UTC)
	clk, zone, ok := UserLocalTime(en, "Asia/Tokyo", sameDayNow)
	if !ok {
		t.Fatal("expected valid Asia/Tokyo")
	}
	if zone != "Asia/Tokyo (UTC+9)" {
		t.Fatalf("en zone = %q, want Asia/Tokyo (UTC+9)", zone)
	}
	if clk == "" {
		t.Fatal("expected non-empty clock text")
	}

	_, zhZone, ok := UserLocalTime(zh, "Asia/Tokyo", sameDayNow)
	if !ok || zhZone != "Asia/Tokyo（UTC+9）" {
		t.Fatalf("zh zone = %q, ok=%v; want Asia/Tokyo（UTC+9）", zhZone, ok)
	}

	// UTC avoids redundant "UTC (UTC)".
	_, utcZone, ok := UserLocalTime(en, "UTC", sameDayNow)
	if !ok || utcZone != "UTC" {
		t.Fatalf("UTC zone = %q, ok=%v; want UTC", utcZone, ok)
	}

	// 2026-06-15 22:30 UTC -> Tuesday 2026-06-16 07:30 in Tokyo (different calendar day).
	nextDayNow := time.Date(2026, time.June, 15, 22, 30, 0, 0, time.UTC)
	nextClk, _, ok := UserLocalTime(en, "Asia/Tokyo", nextDayNow)
	if !ok || !strings.Contains(nextClk, "Tue") {
		t.Fatalf("different-day clock = %q, want weekday prefix Tue", nextClk)
	}

	// Invalid and empty time zones are rejected.
	for _, bad := range []string{"", "Local", "Mars/Olympus", "../UTC"} {
		if _, _, ok := UserLocalTime(en, bad, sameDayNow); ok {
			t.Fatalf("UserLocalTime(%q) unexpectedly succeeded", bad)
		}
	}

	// Error localization.
	if got := MatrixError(en, mxmodel.ErrTimeZoneUnsupported); got != en.ErrTimeZoneUnsupported() {
		t.Fatalf("en unsupported err = %q, want %q", got, en.ErrTimeZoneUnsupported())
	}
	if got := MatrixError(zh, mxmodel.ErrTimeZoneUnsupported); got != zh.ErrTimeZoneUnsupported() {
		t.Fatalf("zh unsupported err = %q, want %q", got, zh.ErrTimeZoneUnsupported())
	}
	if got := MatrixError(en, mxmodel.ErrInvalidTimeZone); got != en.ErrInvalidTimeZone() {
		t.Fatalf("en invalid err = %q, want %q", got, en.ErrInvalidTimeZone())
	}
}
