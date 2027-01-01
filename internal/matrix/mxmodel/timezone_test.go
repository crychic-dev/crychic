// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"testing"
	"time"
)

func TestParseTimeZone(t *testing.T) {
	t.Parallel()
	valid := []string{
		"UTC",
		"Etc/UTC",
		"Europe/London",
		"Asia/Tokyo",
		"America/New_York",
		"Asia/Kolkata",
		"America/Argentina/Buenos_Aires",
	}
	for _, tz := range valid {
		loc, ok := ParseTimeZone(tz)
		if !ok || loc == nil {
			t.Errorf("ParseTimeZone(%q) = %v, %v; want valid location", tz, loc, ok)
		}
	}

	invalid := []string{
		"",
		"   ",
		"Local",
		" Asia/Tokyo",
		"Asia/Tokyo ",
		"/etc/localtime",
		"../UTC",
		"Asia/../UTC",
		`Asia\Tokyo`,
		"Asia/Tokyo\x00",
		"Mars/Olympus_Mons",
		"Not_A_Zone",
		"GMT+99",
	}
	for _, tz := range invalid {
		if loc, ok := ParseTimeZone(tz); ok || loc != nil {
			t.Errorf("ParseTimeZone(%q) = %v, %v; want nil, false", tz, loc, ok)
		}
	}
}

func TestFormatUTCOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		sec  int
		want string
	}{
		{0, "UTC"},
		{9 * 3600, "UTC+9"},
		{-5 * 3600, "UTC-5"},
		{5*3600 + 30*60, "UTC+5:30"},
		{-(3*3600 + 30*60), "UTC-3:30"},
		{12*3600 + 45*60, "UTC+12:45"},
	}
	for _, tt := range tests {
		if got := FormatUTCOffset(tt.sec); got != tt.want {
			t.Errorf("FormatUTCOffset(%d) = %q, want %q", tt.sec, got, tt.want)
		}
	}
}

func TestDetectSystemTimeZone(t *testing.T) {
	t.Parallel()
	noEval := func(string) (string, error) { return "", errors.New("no symlink") }
	noRead := func(string) ([]byte, error) { return nil, errors.New("no file") }

	tests := []struct {
		name         string
		tzEnv        string
		localName    string
		evalSymlinks func(string) (string, error)
		readLink     func(string) (string, error)
		readFile     func(string) ([]byte, error)
		want         string
	}{
		{
			name:         "TZ env direct IANA",
			tzEnv:        "Asia/Tokyo",
			localName:    "Local",
			evalSymlinks: noEval,
			readLink:     noEval,
			readFile:     noRead,
			want:         "Asia/Tokyo",
		},
		{
			name:         "TZ env colon zoneinfo path",
			tzEnv:        ":/usr/share/zoneinfo/Europe/Berlin",
			localName:    "Local",
			evalSymlinks: func(p string) (string, error) { return p, nil },
			readLink:     noEval,
			readFile:     noRead,
			want:         "Europe/Berlin",
		},
		{
			name:         "time.Local name when valid IANA",
			tzEnv:        "",
			localName:    "America/Los_Angeles",
			evalSymlinks: noEval,
			readLink:     noEval,
			readFile:     noRead,
			want:         "America/Los_Angeles",
		},
		{
			name:         "etc localtime symlink",
			tzEnv:        "",
			localName:    "Local",
			evalSymlinks: func(string) (string, error) { return "/usr/share/zoneinfo/posix/Asia/Shanghai", nil },
			readLink:     noEval,
			readFile:     noRead,
			want:         "Asia/Shanghai",
		},
		{
			name:         "etc timezone file fallback",
			tzEnv:        "",
			localName:    "Local",
			evalSymlinks: noEval,
			readLink:     noEval,
			readFile:     func(string) ([]byte, error) { return []byte("Pacific/Auckland\n"), nil },
			want:         "Pacific/Auckland",
		},
		{
			name:         "invalid values ignored",
			tzEnv:        "Invalid/Place",
			localName:    "Local",
			evalSymlinks: func(string) (string, error) { return "/usr/share/zoneinfo/Bogus/Zone", nil },
			readLink:     noEval,
			readFile:     func(string) ([]byte, error) { return []byte("Local\n"), nil },
			want:         "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := detectSystemTimeZone(tt.tzEnv, tt.localName, tt.evalSymlinks, tt.readLink, tt.readFile)
			if got != tt.want {
				t.Fatalf("detectSystemTimeZone = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSearchTimeZones(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	// Every listed zone must be accepted by ParseTimeZone (backed by embedded tzdata).
	for _, name := range ianaTimeZones {
		if _, ok := ParseTimeZone(name); !ok {
			t.Fatalf("ianaTimeZones entry %q rejected by ParseTimeZone", name)
		}
	}

	// City prefix match ranks Tokyo first.
	got := SearchTimeZones("tok", now, 8)
	if len(got) == 0 || got[0].Name != "Asia/Tokyo" || got[0].Offset != "UTC+9" {
		t.Fatalf("SearchTimeZones(\"tok\") = %+v, want Asia/Tokyo (UTC+9) first", got)
	}

	// Spaces match underscores ("new york" -> "America/New_York").
	got = SearchTimeZones("new york", now, 8)
	if len(got) == 0 || got[0].Name != "America/New_York" || got[0].Offset != "UTC-5" {
		t.Fatalf("SearchTimeZones(\"new york\") = %+v, want America/New_York (UTC-5) first", got)
	}

	got = SearchTimeZones("new york", now.AddDate(0, 6, 0), 8)
	if len(got) == 0 || got[0].Name != "America/New_York" || got[0].Offset != "UTC-4" {
		t.Fatalf("July search = %+v, want America/New_York (UTC-4) first", got)
	}

	got = SearchTimeZones("UTC", now, 1)
	if len(got) != 1 || got[0].Name != "UTC" {
		t.Fatalf("UTC search with limit 1 = %+v, want only UTC", got)
	}

	// Area prefix match.
	got = SearchTimeZones("asia/sh", now, 8)
	if len(got) == 0 || got[0].Name != "Asia/Shanghai" || got[0].Offset != "UTC+8" {
		t.Fatalf("SearchTimeZones(\"asia/sh\") = %+v, want Asia/Shanghai (UTC+8) first", got)
	}

	// UTC offset match.
	got = SearchTimeZones("UTC+9", now, 8)
	if len(got) == 0 {
		t.Fatal("SearchTimeZones(\"UTC+9\") returned no matches")
	}
	for _, opt := range got {
		if opt.Offset != "UTC+9" && opt.Offset != "UTC+9:30" {
			t.Fatalf("SearchTimeZones(\"UTC+9\") returned unexpected offset %+v", opt)
		}
	}

	// Empty or unmatched query returns nil.
	if got := SearchTimeZones("   ", now, 8); len(got) != 0 {
		t.Fatalf("SearchTimeZones(blank) = %+v, want nil", got)
	}
	if got := SearchTimeZones("Not/Valid", now, 8); len(got) != 0 {
		t.Fatalf("SearchTimeZones(Not/Valid) = %+v, want nil", got)
	}
}

func TestTimeZoneAliasesRegionsAndEasterEggs(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	// Every alias target and popular zone must be canonical and valid.
	cat := tzCatalog()
	for _, name := range popularTimeZones {
		if _, ok := cat.byName[name]; !ok {
			t.Fatalf("popularTimeZones entry %q not in ianaTimeZones", name)
		}
	}
	for _, a := range timeZoneAliases {
		if _, ok := cat.byName[a.target]; !ok {
			t.Fatalf("alias %q targets %q which is not in ianaTimeZones", a.key, a.target)
		}
		if got := normalizeTimeZoneQuery(a.key); got != a.key {
			t.Fatalf("alias key %q is not normalized (want %q)", a.key, got)
		}
	}

	// Geographic region partitions cover all canonical IANA zones cleanly.
	all := ListTimeZones(now, TimeZoneRegionAll)
	if len(all) != len(ianaTimeZones) {
		t.Fatalf("ListTimeZones(All) len = %d, want %d", len(all), len(ianaTimeZones))
	}
	pop := ListTimeZones(now, TimeZoneRegionPopular)
	if len(pop) != len(popularTimeZones) {
		t.Fatalf("ListTimeZones(Popular) len = %d, want %d", len(pop), len(popularTimeZones))
	}
	regionTotal := 0
	for _, region := range TimeZoneRegions() {
		if region == TimeZoneRegionPopular || region == TimeZoneRegionAll {
			continue
		}
		regionTotal += len(ListTimeZones(now, region))
	}
	if regionTotal != len(ianaTimeZones) {
		t.Fatalf("sum of geographic region lists = %d, want %d", regionTotal, len(ianaTimeZones))
	}

	// Case- and space-insensitive canonicalization.
	for _, tc := range []struct{ query, want string }{
		{"asia/shanghai", "Asia/Shanghai"},
		{"America/New York", "America/New_York"},
		{"utc", "UTC"},
	} {
		res := SearchTimeZonesRich(tc.query, now, 8)
		if len(res.Options) == 0 || res.Options[0].Name != tc.want {
			t.Fatalf("SearchTimeZonesRich(%q) = %+v, want %q first", tc.query, res.Options, tc.want)
		}
	}

	// All 13 curated notes / easter eggs.
	noteCases := []struct {
		query      string
		wantTarget string
		wantNote   TimeZoneNote
	}{
		{"Beijing", "Asia/Shanghai", TimeZoneNoteBeijing},
		{"北京", "Asia/Shanghai", TimeZoneNoteBeijing},
		{"Asia/Beijing", "Asia/Shanghai", TimeZoneNoteBeijing},
		{"beij", "Asia/Shanghai", TimeZoneNoteBeijing},
		{"San Francisco", "America/Los_Angeles", TimeZoneNoteSanFrancisco},
		{"硅谷", "America/Los_Angeles", TimeZoneNoteSanFrancisco},
		{"SF", "America/Los_Angeles", TimeZoneNoteSanFrancisco},
		{"Osaka", "Asia/Tokyo", TimeZoneNoteKansai},
		{"京都", "Asia/Tokyo", TimeZoneNoteKansai},
		{"Washington DC", "America/New_York", TimeZoneNoteWashingtonDC},
		{"华盛顿", "America/New_York", TimeZoneNoteWashingtonDC},
		{"Europe/Kiev", "Europe/Kyiv", TimeZoneNoteLegacyLink},
		{"US/Pacific", "America/Los_Angeles", TimeZoneNoteLegacyLink},
		{"PRC", "Asia/Shanghai", TimeZoneNoteLegacyLink},
		{"Asia/Chongqing", "Asia/Shanghai", TimeZoneNoteLegacyLink},
		{"ISS", "UTC", TimeZoneNoteISS},
		{"国际空间站", "UTC", TimeZoneNoteISS},
		{"Moon", "UTC", TimeZoneNoteMoon},
		{"月球", "UTC", TimeZoneNoteMoon},
		{"Null Island", "UTC", TimeZoneNoteNullIsland},
		{"0,0", "UTC", TimeZoneNoteNullIsland},
		{"UTC+14", "Pacific/Kiritimati", TimeZoneNoteEarliestNewYear},
		{"Kiritimati", "Pacific/Kiritimati", TimeZoneNoteEarliestNewYear},
		{"Crychic", "Asia/Tokyo", TimeZoneNoteCrychic},
	}
	for _, tc := range noteCases {
		res := SearchTimeZonesRich(tc.query, now, 8)
		if len(res.Options) == 0 {
			t.Fatalf("SearchTimeZonesRich(%q) returned no options", tc.query)
		}
		if res.Options[0].Name != tc.wantTarget || res.Options[0].Note != tc.wantNote {
			t.Fatalf("SearchTimeZonesRich(%q)[0] = (%q, note=%d), want (%q, note=%d)",
				tc.query, res.Options[0].Name, res.Options[0].Note, tc.wantTarget, tc.wantNote)
		}
	}

	// #5 Urumqi returns both Asia/Urumqi (UTC+6) and Asia/Shanghai (UTC+8).
	for _, q := range []string{"乌鲁木齐", "Urumqi", "新疆"} {
		res := SearchTimeZonesRich(q, now, 8)
		if len(res.Options) < 2 || res.Options[0].Name != "Asia/Urumqi" || res.Options[1].Name != "Asia/Shanghai" {
			t.Fatalf("SearchTimeZonesRich(%q) = %+v, want Asia/Urumqi then Asia/Shanghai", q, res.Options)
		}
		if res.Options[0].Note != TimeZoneNoteUrumqi {
			t.Fatalf("SearchTimeZonesRich(%q)[0].Note = %d, want TimeZoneNoteUrumqi", q, res.Options[0].Note)
		}
	}

	// #7 Etc/GMT+8 warns about POSIX sign inversion and shows both UTC-8 and UTC+8 zones.
	etcRes := SearchTimeZonesRich("Etc/GMT+8", now, 8)
	if len(etcRes.Options) < 2 {
		t.Fatalf("SearchTimeZonesRich(Etc/GMT+8) = %+v, want both UTC-8 and UTC+8 zones", etcRes.Options)
	}
	var sawMinus8, sawPlus8 bool
	for _, opt := range etcRes.Options {
		if opt.Note != TimeZoneNoteEtcGMTSign || opt.MatchedAlias != "Etc/GMT+8" || opt.NoteOffset != "UTC-8" {
			t.Fatalf("Etc/GMT+8 option = %+v, want POSIX sign note for UTC-8", opt)
		}
		if opt.Offset == "UTC-8" {
			sawMinus8 = true
		}
		if opt.Offset == "UTC+8" {
			sawPlus8 = true
		}
	}
	if !sawMinus8 || !sawPlus8 {
		t.Fatalf("Etc/GMT+8 options missing expected offsets: minus8=%v plus8=%v (%+v)", sawMinus8, sawPlus8, etcRes.Options)
	}

	// #10 Mars returns an empty-state note with no selectable Earth zones,
	// while "mar" still matches Earth zones.
	for _, q := range []string{"Mars", "Mars/Olympus", "火星"} {
		res := SearchTimeZonesRich(q, now, 8)
		if len(res.Options) != 0 || res.EmptyNote != TimeZoneNoteMars {
			t.Fatalf("SearchTimeZonesRich(%q) = %+v, want empty options + TimeZoneNoteMars", q, res)
		}
	}
	if res := SearchTimeZonesRich("mar", now, 8); len(res.Options) == 0 || res.EmptyNote != TimeZoneNoteNone {
		t.Fatalf("SearchTimeZonesRich(\"mar\") = %+v, want Earth zone matches", res)
	}

	// Ambiguous CST returns China, Central, and Cuba candidates.
	cst := SearchTimeZonesRich("CST", now, 8)
	if len(cst.Options) != 3 {
		t.Fatalf("SearchTimeZonesRich(CST) = %+v, want 3 candidates", cst.Options)
	}
	if cst.Options[0].Name != "Asia/Shanghai" || cst.Options[1].Name != "America/Chicago" || cst.Options[2].Name != "America/Havana" {
		t.Fatalf("SearchTimeZonesRich(CST) order = %+v", cst.Options)
	}

	// Offset queries normalize GMT+8, +08:00, and 东八区, putting popular zones first.
	for _, q := range []string{"GMT+8", "+08:00", "东八区", "東八區"} {
		got := SearchTimeZones(q, now, 8)
		if len(got) == 0 || got[0].Name != "Asia/Shanghai" || got[0].Offset != "UTC+8" {
			t.Fatalf("SearchTimeZones(%q) = %+v, want Asia/Shanghai (UTC+8) first", q, got)
		}
	}
}
