// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// TimeZoneRegion identifies a top-level browsing group for IANA time zones.
type TimeZoneRegion string

const (
	TimeZoneRegionPopular   TimeZoneRegion = "popular"
	TimeZoneRegionAll       TimeZoneRegion = "all"
	TimeZoneRegionAsia      TimeZoneRegion = "Asia"
	TimeZoneRegionEurope    TimeZoneRegion = "Europe"
	TimeZoneRegionAmerica   TimeZoneRegion = "America"
	TimeZoneRegionPacific   TimeZoneRegion = "Pacific"
	TimeZoneRegionAustralia TimeZoneRegion = "Australia"
	TimeZoneRegionAfrica    TimeZoneRegion = "Africa"
	TimeZoneRegionOther     TimeZoneRegion = "Other"
)

// TimeZoneRegions returns the ordered region tabs for browsing IANA time zones.
func TimeZoneRegions() []TimeZoneRegion {
	return []TimeZoneRegion{
		TimeZoneRegionPopular,
		TimeZoneRegionAll,
		TimeZoneRegionAsia,
		TimeZoneRegionEurope,
		TimeZoneRegionAmerica,
		TimeZoneRegionPacific,
		TimeZoneRegionAustralia,
		TimeZoneRegionAfrica,
		TimeZoneRegionOther,
	}
}

// TimeZoneNote identifies a localized hint or easter egg attached to a search
// candidate or empty search result.
type TimeZoneNote uint8

const (
	TimeZoneNoteNone TimeZoneNote = iota
	TimeZoneNoteMatchedAlias
	TimeZoneNoteLegacyLink
	TimeZoneNoteBeijing
	TimeZoneNoteSanFrancisco
	TimeZoneNoteKansai
	TimeZoneNoteWashingtonDC
	TimeZoneNoteUrumqi
	TimeZoneNoteEtcGMTSign
	TimeZoneNoteISS
	TimeZoneNoteMoon
	TimeZoneNoteMars
	TimeZoneNoteNullIsland
	TimeZoneNoteEarliestNewYear
	TimeZoneNoteCrychic
)

// TimeZoneOption is a single canonical IANA time zone candidate.
type TimeZoneOption struct {
	Name         string
	Offset       string
	Region       TimeZoneRegion
	MatchedAlias string
	Note         TimeZoneNote
	NoteOffset   string
}

// TimeZoneSearchResult holds canonical matches for a query plus an optional
// empty-state note when no Earth time zone applies (for example "Mars").
type TimeZoneSearchResult struct {
	Options   []TimeZoneOption
	EmptyNote TimeZoneNote
}

type timeZoneEntry struct {
	name        string
	lower       string
	leaf        string
	region      TimeZoneRegion
	popularRank int // 0 when not in popularTimeZones; 1-based rank otherwise
	load        func() *time.Location
}

type timeZoneCatalog struct {
	entries []timeZoneEntry
	byName  map[string]int
	popular []int
}

func timeZoneRegionOf(name string) TimeZoneRegion {
	prefix, _, ok := strings.Cut(name, "/")
	if !ok {
		return TimeZoneRegionOther
	}
	switch TimeZoneRegion(prefix) {
	case TimeZoneRegionAsia, TimeZoneRegionEurope, TimeZoneRegionAmerica,
		TimeZoneRegionPacific, TimeZoneRegionAustralia, TimeZoneRegionAfrica:
		return TimeZoneRegion(prefix)
	default:
		return TimeZoneRegionOther
	}
}

var popularTimeZones = []string{
	"UTC",
	"Asia/Shanghai",
	"Asia/Hong_Kong",
	"Asia/Taipei",
	"Asia/Tokyo",
	"Asia/Seoul",
	"Asia/Singapore",
	"Asia/Kolkata",
	"Asia/Dubai",
	"Europe/London",
	"Europe/Berlin",
	"Europe/Paris",
	"America/New_York",
	"America/Chicago",
	"America/Denver",
	"America/Los_Angeles",
	"Australia/Sydney",
	"Pacific/Auckland",
}

var tzCatalog = sync.OnceValue(func() timeZoneCatalog {
	popRank := make(map[string]int, len(popularTimeZones))
	for i, name := range popularTimeZones {
		popRank[name] = i + 1
	}
	entries := make([]timeZoneEntry, len(ianaTimeZones))
	byName := make(map[string]int, len(ianaTimeZones))
	for i, name := range ianaTimeZones {
		lower := strings.ToLower(name)
		entries[i] = timeZoneEntry{
			name:        name,
			lower:       lower,
			leaf:        lower[strings.LastIndexByte(lower, '/')+1:],
			region:      timeZoneRegionOf(name),
			popularRank: popRank[name],
			load: sync.OnceValue(func() *time.Location {
				loc, _ := ParseTimeZone(name)
				return loc
			}),
		}
		byName[name] = i
	}
	popular := make([]int, 0, len(popularTimeZones))
	for _, name := range popularTimeZones {
		if idx, ok := byName[name]; ok {
			popular = append(popular, idx)
		}
	}
	return timeZoneCatalog{
		entries: entries,
		byName:  byName,
		popular: popular,
	}
})

func (e timeZoneEntry) option(now time.Time) TimeZoneOption {
	opt := TimeZoneOption{Name: e.name, Region: e.region}
	if loc := e.load(); loc != nil {
		_, sec := now.In(loc).Zone()
		opt.Offset = FormatUTCOffset(sec)
	}
	return opt
}

// TimeZoneOptionFor returns the TimeZoneOption for a canonical IANA time zone.
func TimeZoneOptionFor(name string, now time.Time) (TimeZoneOption, bool) {
	cat := tzCatalog()
	idx, ok := cat.byName[name]
	if !ok {
		return TimeZoneOption{}, false
	}
	return cat.entries[idx].option(now), true
}

// ListTimeZones returns canonical IANA time zones for the given browsing region.
func ListTimeZones(now time.Time, region TimeZoneRegion) []TimeZoneOption {
	cat := tzCatalog()
	switch region {
	case TimeZoneRegionPopular:
		out := make([]TimeZoneOption, 0, len(cat.popular))
		for _, idx := range cat.popular {
			out = append(out, cat.entries[idx].option(now))
		}
		return out
	case "", TimeZoneRegionAll:
		out := make([]TimeZoneOption, 0, len(cat.entries))
		for _, e := range cat.entries {
			out = append(out, e.option(now))
		}
		return out
	default:
		out := make([]TimeZoneOption, 0, 64)
		for _, e := range cat.entries {
			if e.region == region {
				out = append(out, e.option(now))
			}
		}
		return out
	}
}

// SearchTimeZones returns up to limit canonical IANA time zones matching query.
// Matches are case-insensitive, treat spaces and underscores interchangeably,
// resolve common IANA links, city aliases, and abbreviations, and also match
// UTC/GMT offsets (such as "UTC+9", "GMT+8", "+8", or "东八区").
func SearchTimeZones(query string, now time.Time, limit int) []TimeZoneOption {
	return SearchTimeZonesRich(query, now, limit).Options
}

// SearchTimeZonesRich returns canonical time zone matches along with alias
// explanations, easter-egg notes, and empty-state hints (such as "Mars").
func SearchTimeZonesRich(query string, now time.Time, limit int) TimeZoneSearchResult {
	q := normalizeTimeZoneQuery(query)
	if q == "" || limit <= 0 {
		return TimeZoneSearchResult{}
	}
	if isMarsQuery(q) {
		return TimeZoneSearchResult{EmptyNote: TimeZoneNoteMars}
	}

	cat := tzCatalog()
	qUnder := strings.ReplaceAll(q, " ", "_")

	if etcAlias, actualSec, intuitiveSec, ok := parseEtcGMTOffset(qUnder); ok {
		return TimeZoneSearchResult{
			Options: searchEtcGMTSign(cat, etcAlias, actualSec, intuitiveSec, now, limit),
		}
	}

	entries := cat.entries
	seen := make([]bool, len(entries))
	out := make([]TimeZoneOption, 0, min(limit, len(entries)))

	addEntry := func(idx int, matchedAlias string, note TimeZoneNote) bool {
		if idx < 0 || idx >= len(entries) || seen[idx] {
			return false
		}
		seen[idx] = true
		opt := entries[idx].option(now)
		opt.MatchedAlias = matchedAlias
		opt.Note = note
		if opt.Note == TimeZoneNoteNone {
			opt.Note = directSpecialNote(opt.Name, q)
		}
		out = append(out, opt)
		return len(out) == limit
	}

	// 1. Exact canonical match (case- and space-insensitive).
	for i, e := range entries {
		if e.lower == qUnder {
			if addEntry(i, "", TimeZoneNoteNone) {
				return TimeZoneSearchResult{Options: out}
			}
		}
	}

	// 2. Exact alias / legacy link / abbreviation match.
	for _, a := range timeZoneAliases {
		if a.key == q || a.key == qUnder {
			note := a.note
			if note == TimeZoneNoteNone {
				note = TimeZoneNoteMatchedAlias
			}
			if idx, ok := cat.byName[a.target]; ok {
				if addEntry(idx, a.display, note) {
					return TimeZoneSearchResult{Options: out}
				}
			}
		}
	}

	// 3. Direct IANA leaf prefix, full prefix, and substring buckets.
	var leafPrefix, fullPrefix, substr []int
	for i, e := range entries {
		if seen[i] {
			continue
		}
		switch {
		case strings.HasPrefix(e.leaf, qUnder):
			leafPrefix = append(leafPrefix, i)
		case strings.HasPrefix(e.lower, qUnder):
			fullPrefix = append(fullPrefix, i)
		case strings.Contains(e.lower, qUnder):
			substr = append(substr, i)
		}
	}
	for _, i := range leafPrefix {
		if addEntry(i, "", TimeZoneNoteNone) {
			return TimeZoneSearchResult{Options: out}
		}
	}
	for _, i := range fullPrefix {
		if addEntry(i, "", TimeZoneNoteNone) {
			return TimeZoneSearchResult{Options: out}
		}
	}

	// 4. Alias prefix matches (require >=3 ASCII bytes or >=2 non-ASCII runes
	// so single-letter typing stays anchored to real IANA names).
	if allowAliasPrefix(q) {
		for _, a := range timeZoneAliases {
			if a.exactOnly {
				continue
			}
			if strings.HasPrefix(a.key, q) || strings.HasPrefix(a.key, qUnder) {
				note := a.note
				if note == TimeZoneNoteNone {
					note = TimeZoneNoteMatchedAlias
				}
				if idx, ok := cat.byName[a.target]; ok {
					if addEntry(idx, a.display, note) {
						return TimeZoneSearchResult{Options: out}
					}
				}
			}
		}
	}

	// 5. Direct IANA substring matches.
	for _, i := range substr {
		if addEntry(i, "", TimeZoneNoteNone) {
			return TimeZoneSearchResult{Options: out}
		}
	}

	// 6. UTC / GMT / Chinese zone offset matches (popular zones first).
	if offsetQuery, exactOffset, ok := parseUTCOffsetQuery(q); ok {
		offsetLower := strings.ToLower(offsetQuery)
		var popExact, otherExact, popPrefix, otherPrefix []int
		for i, e := range entries {
			if seen[i] {
				continue
			}
			off := strings.ToLower(e.option(now).Offset)
			if off == offsetLower {
				if e.popularRank > 0 {
					popExact = append(popExact, i)
				} else {
					otherExact = append(otherExact, i)
				}
			} else if !exactOffset && strings.HasPrefix(off, offsetLower+":") {
				if e.popularRank > 0 {
					popPrefix = append(popPrefix, i)
				} else {
					otherPrefix = append(otherPrefix, i)
				}
			}
		}
		// Preserve popularTimeZones ordering inside popular buckets.
		sortByPopularRank(entries, popExact)
		sortByPopularRank(entries, popPrefix)
		for _, bucket := range [][]int{popExact, otherExact, popPrefix, otherPrefix} {
			for _, i := range bucket {
				if addEntry(i, "", TimeZoneNoteNone) {
					return TimeZoneSearchResult{Options: out}
				}
			}
		}
	}

	return TimeZoneSearchResult{Options: out}
}

func sortByPopularRank(entries []timeZoneEntry, indices []int) {
	for i := 1; i < len(indices); i++ {
		key := indices[i]
		rank := entries[key].popularRank
		j := i - 1
		for j >= 0 && entries[indices[j]].popularRank > rank {
			indices[j+1] = indices[j]
			j--
		}
		indices[j+1] = key
	}
}

func normalizeTimeZoneQuery(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.NewReplacer(
		"　", " ",
		"＋", "+",
		"－", "-",
		"：", ":",
		"，", ",",
	).Replace(s)
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func allowAliasPrefix(q string) bool {
	if isASCII(q) {
		return len(q) >= 3
	}
	return utf8.RuneCountInString(q) >= 2
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func directSpecialNote(name, q string) TimeZoneNote {
	switch name {
	case "Asia/Urumqi":
		if strings.Contains(q, "urumq") || strings.Contains(q, "乌鲁") || strings.Contains(q, "烏魯") || strings.Contains(q, "新疆") || strings.Contains(q, "xinjiang") || strings.Contains(q, "ウルムチ") {
			return TimeZoneNoteUrumqi
		}
	case "Pacific/Kiritimati":
		return TimeZoneNoteEarliestNewYear
	}
	return TimeZoneNoteNone
}

func isMarsQuery(q string) bool {
	switch q {
	case "mars", "mtc", "martian", "mars/olympus", "火星", "火星时间", "火星時間":
		return true
	}
	return strings.HasPrefix(q, "mars/")
}

func parseEtcGMTOffset(q string) (alias string, actualSec, intuitiveSec int, ok bool) {
	rest, found := strings.CutPrefix(q, "etc/gmt")
	if !found || len(rest) < 2 {
		return "", 0, 0, false
	}
	sign := rest[0]
	if sign != '+' && sign != '-' {
		return "", 0, 0, false
	}
	h, err := strconv.Atoi(rest[1:])
	if err != nil || h <= 0 || h > 14 {
		return "", 0, 0, false
	}
	if sign == '+' {
		return fmt.Sprintf("Etc/GMT+%d", h), -h * 3600, h * 3600, true
	}
	return fmt.Sprintf("Etc/GMT-%d", h), h * 3600, -h * 3600, true
}

func searchEtcGMTSign(cat timeZoneCatalog, alias string, actualSec, intuitiveSec int, now time.Time, limit int) []TimeZoneOption {
	actualOff := FormatUTCOffset(actualSec)
	intuitiveOff := FormatUTCOffset(intuitiveSec)
	seen := make([]bool, len(cat.entries))
	out := make([]TimeZoneOption, 0, limit)

	collect := func(targetOff string, capCount int) {
		var pop, other []int
		for i, e := range cat.entries {
			if seen[i] {
				continue
			}
			if e.option(now).Offset == targetOff {
				if e.popularRank > 0 {
					pop = append(pop, i)
				} else {
					other = append(other, i)
				}
			}
		}
		sortByPopularRank(cat.entries, pop)
		added := 0
		for _, bucket := range [][]int{pop, other} {
			for _, i := range bucket {
				if len(out) >= limit || added >= capCount {
					return
				}
				seen[i] = true
				opt := cat.entries[i].option(now)
				opt.MatchedAlias = alias
				opt.Note = TimeZoneNoteEtcGMTSign
				opt.NoteOffset = actualOff
				out = append(out, opt)
				added++
			}
		}
	}

	half := max(1, limit/2)
	collect(actualOff, half)
	collect(intuitiveOff, limit-len(out))
	return out
}

func parseUTCOffsetQuery(q string) (target string, exactOnly bool, ok bool) {
	if zhTarget, zhOK := parseChineseZoneOffset(q); zhOK {
		return zhTarget, true, true
	}
	compact := strings.ReplaceAll(q, " ", "")
	rest := compact
	hasPrefix := false
	switch {
	case strings.HasPrefix(compact, "utc"):
		rest = compact[3:]
		hasPrefix = true
	case strings.HasPrefix(compact, "gmt"):
		rest = compact[3:]
		hasPrefix = true
	case strings.HasPrefix(compact, "+") || strings.HasPrefix(compact, "-"):
	default:
		return "", false, false
	}
	if rest == "" {
		if hasPrefix {
			return "UTC", true, true
		}
		return "", false, false
	}
	sign := rest[0]
	if sign != '+' && sign != '-' {
		return "", false, false
	}
	body := rest[1:]
	if body == "" {
		return "", false, false
	}
	hStr, mStr, hasColon := strings.Cut(body, ":")
	h, err := strconv.Atoi(hStr)
	if err != nil || h < 0 || h > 14 {
		return "", false, false
	}
	m := 0
	if hasColon {
		if len(mStr) != 2 {
			return "", false, false
		}
		m, err = strconv.Atoi(mStr)
		if err != nil || m < 0 || m >= 60 {
			return "", false, false
		}
	}
	if h == 0 && m == 0 {
		return "UTC", true, true
	}
	if m == 0 {
		return fmt.Sprintf("UTC%c%d", sign, h), hasColon, true
	}
	return fmt.Sprintf("UTC%c%d:%02d", sign, h, m), true, true
}

func parseChineseZoneOffset(q string) (string, bool) {
	switch q {
	case "零时区", "零時區", "中时区", "中時區":
		return "UTC", true
	}
	var sign byte
	var rest string
	switch {
	case strings.HasPrefix(q, "东"):
		sign, rest = '+', strings.TrimPrefix(q, "东")
	case strings.HasPrefix(q, "東"):
		sign, rest = '+', strings.TrimPrefix(q, "東")
	case strings.HasPrefix(q, "西"):
		sign, rest = '-', strings.TrimPrefix(q, "西")
	default:
		return "", false
	}
	var trimmed string
	switch {
	case strings.HasSuffix(rest, "区"):
		trimmed = strings.TrimSuffix(rest, "区")
	case strings.HasSuffix(rest, "區"):
		trimmed = strings.TrimSuffix(rest, "區")
	default:
		return "", false
	}
	h, ok := parseZoneHourToken(trimmed)
	if !ok || h < 1 || h > 14 {
		return "", false
	}
	return fmt.Sprintf("UTC%c%d", sign, h), true
}

func parseZoneHourToken(s string) (int, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	switch s {
	case "一":
		return 1, true
	case "二":
		return 2, true
	case "三":
		return 3, true
	case "四":
		return 4, true
	case "五":
		return 5, true
	case "六":
		return 6, true
	case "七":
		return 7, true
	case "八":
		return 8, true
	case "九":
		return 9, true
	case "十":
		return 10, true
	case "十一":
		return 11, true
	case "十二":
		return 12, true
	case "十三":
		return 13, true
	case "十四":
		return 14, true
	default:
		return 0, false
	}
}

// ianaTimeZones lists canonical IANA Time Zone Database identifiers (zone.tab + UTC).
var ianaTimeZones = []string{
	"Africa/Abidjan",
	"Africa/Accra",
	"Africa/Addis_Ababa",
	"Africa/Algiers",
	"Africa/Asmara",
	"Africa/Bamako",
	"Africa/Bangui",
	"Africa/Banjul",
	"Africa/Bissau",
	"Africa/Blantyre",
	"Africa/Brazzaville",
	"Africa/Bujumbura",
	"Africa/Cairo",
	"Africa/Casablanca",
	"Africa/Ceuta",
	"Africa/Conakry",
	"Africa/Dakar",
	"Africa/Dar_es_Salaam",
	"Africa/Djibouti",
	"Africa/Douala",
	"Africa/El_Aaiun",
	"Africa/Freetown",
	"Africa/Gaborone",
	"Africa/Harare",
	"Africa/Johannesburg",
	"Africa/Juba",
	"Africa/Kampala",
	"Africa/Khartoum",
	"Africa/Kigali",
	"Africa/Kinshasa",
	"Africa/Lagos",
	"Africa/Libreville",
	"Africa/Lome",
	"Africa/Luanda",
	"Africa/Lubumbashi",
	"Africa/Lusaka",
	"Africa/Malabo",
	"Africa/Maputo",
	"Africa/Maseru",
	"Africa/Mbabane",
	"Africa/Mogadishu",
	"Africa/Monrovia",
	"Africa/Nairobi",
	"Africa/Ndjamena",
	"Africa/Niamey",
	"Africa/Nouakchott",
	"Africa/Ouagadougou",
	"Africa/Porto-Novo",
	"Africa/Sao_Tome",
	"Africa/Tripoli",
	"Africa/Tunis",
	"Africa/Windhoek",
	"America/Adak",
	"America/Anchorage",
	"America/Anguilla",
	"America/Antigua",
	"America/Araguaina",
	"America/Argentina/Buenos_Aires",
	"America/Argentina/Catamarca",
	"America/Argentina/Cordoba",
	"America/Argentina/Jujuy",
	"America/Argentina/La_Rioja",
	"America/Argentina/Mendoza",
	"America/Argentina/Rio_Gallegos",
	"America/Argentina/Salta",
	"America/Argentina/San_Juan",
	"America/Argentina/San_Luis",
	"America/Argentina/Tucuman",
	"America/Argentina/Ushuaia",
	"America/Aruba",
	"America/Asuncion",
	"America/Atikokan",
	"America/Bahia",
	"America/Bahia_Banderas",
	"America/Barbados",
	"America/Belem",
	"America/Belize",
	"America/Blanc-Sablon",
	"America/Boa_Vista",
	"America/Bogota",
	"America/Boise",
	"America/Cambridge_Bay",
	"America/Campo_Grande",
	"America/Cancun",
	"America/Caracas",
	"America/Cayenne",
	"America/Cayman",
	"America/Chicago",
	"America/Chihuahua",
	"America/Ciudad_Juarez",
	"America/Costa_Rica",
	"America/Coyhaique",
	"America/Creston",
	"America/Cuiaba",
	"America/Curacao",
	"America/Danmarkshavn",
	"America/Dawson",
	"America/Dawson_Creek",
	"America/Denver",
	"America/Detroit",
	"America/Dominica",
	"America/Edmonton",
	"America/Eirunepe",
	"America/El_Salvador",
	"America/Fort_Nelson",
	"America/Fortaleza",
	"America/Glace_Bay",
	"America/Goose_Bay",
	"America/Grand_Turk",
	"America/Grenada",
	"America/Guadeloupe",
	"America/Guatemala",
	"America/Guayaquil",
	"America/Guyana",
	"America/Halifax",
	"America/Havana",
	"America/Hermosillo",
	"America/Indiana/Indianapolis",
	"America/Indiana/Knox",
	"America/Indiana/Marengo",
	"America/Indiana/Petersburg",
	"America/Indiana/Tell_City",
	"America/Indiana/Vevay",
	"America/Indiana/Vincennes",
	"America/Indiana/Winamac",
	"America/Inuvik",
	"America/Iqaluit",
	"America/Jamaica",
	"America/Juneau",
	"America/Kentucky/Louisville",
	"America/Kentucky/Monticello",
	"America/Kralendijk",
	"America/La_Paz",
	"America/Lima",
	"America/Los_Angeles",
	"America/Lower_Princes",
	"America/Maceio",
	"America/Managua",
	"America/Manaus",
	"America/Marigot",
	"America/Martinique",
	"America/Matamoros",
	"America/Mazatlan",
	"America/Menominee",
	"America/Merida",
	"America/Metlakatla",
	"America/Mexico_City",
	"America/Miquelon",
	"America/Moncton",
	"America/Monterrey",
	"America/Montevideo",
	"America/Montserrat",
	"America/Nassau",
	"America/New_York",
	"America/Nome",
	"America/Noronha",
	"America/North_Dakota/Beulah",
	"America/North_Dakota/Center",
	"America/North_Dakota/New_Salem",
	"America/Nuuk",
	"America/Ojinaga",
	"America/Panama",
	"America/Paramaribo",
	"America/Phoenix",
	"America/Port-au-Prince",
	"America/Port_of_Spain",
	"America/Porto_Velho",
	"America/Puerto_Rico",
	"America/Punta_Arenas",
	"America/Rankin_Inlet",
	"America/Recife",
	"America/Regina",
	"America/Resolute",
	"America/Rio_Branco",
	"America/Santarem",
	"America/Santiago",
	"America/Santo_Domingo",
	"America/Sao_Paulo",
	"America/Scoresbysund",
	"America/Sitka",
	"America/St_Barthelemy",
	"America/St_Johns",
	"America/St_Kitts",
	"America/St_Lucia",
	"America/St_Thomas",
	"America/St_Vincent",
	"America/Swift_Current",
	"America/Tegucigalpa",
	"America/Thule",
	"America/Tijuana",
	"America/Toronto",
	"America/Tortola",
	"America/Vancouver",
	"America/Whitehorse",
	"America/Winnipeg",
	"America/Yakutat",
	"Antarctica/Casey",
	"Antarctica/Davis",
	"Antarctica/DumontDUrville",
	"Antarctica/Macquarie",
	"Antarctica/Mawson",
	"Antarctica/McMurdo",
	"Antarctica/Palmer",
	"Antarctica/Rothera",
	"Antarctica/Syowa",
	"Antarctica/Troll",
	"Antarctica/Vostok",
	"Arctic/Longyearbyen",
	"Asia/Aden",
	"Asia/Almaty",
	"Asia/Amman",
	"Asia/Anadyr",
	"Asia/Aqtau",
	"Asia/Aqtobe",
	"Asia/Ashgabat",
	"Asia/Atyrau",
	"Asia/Baghdad",
	"Asia/Bahrain",
	"Asia/Baku",
	"Asia/Bangkok",
	"Asia/Barnaul",
	"Asia/Beirut",
	"Asia/Bishkek",
	"Asia/Brunei",
	"Asia/Chita",
	"Asia/Colombo",
	"Asia/Damascus",
	"Asia/Dhaka",
	"Asia/Dili",
	"Asia/Dubai",
	"Asia/Dushanbe",
	"Asia/Famagusta",
	"Asia/Gaza",
	"Asia/Hebron",
	"Asia/Ho_Chi_Minh",
	"Asia/Hong_Kong",
	"Asia/Hovd",
	"Asia/Irkutsk",
	"Asia/Jakarta",
	"Asia/Jayapura",
	"Asia/Jerusalem",
	"Asia/Kabul",
	"Asia/Kamchatka",
	"Asia/Karachi",
	"Asia/Kathmandu",
	"Asia/Khandyga",
	"Asia/Kolkata",
	"Asia/Krasnoyarsk",
	"Asia/Kuala_Lumpur",
	"Asia/Kuching",
	"Asia/Kuwait",
	"Asia/Macau",
	"Asia/Magadan",
	"Asia/Makassar",
	"Asia/Manila",
	"Asia/Muscat",
	"Asia/Nicosia",
	"Asia/Novokuznetsk",
	"Asia/Novosibirsk",
	"Asia/Omsk",
	"Asia/Oral",
	"Asia/Phnom_Penh",
	"Asia/Pontianak",
	"Asia/Pyongyang",
	"Asia/Qatar",
	"Asia/Qostanay",
	"Asia/Qyzylorda",
	"Asia/Riyadh",
	"Asia/Sakhalin",
	"Asia/Samarkand",
	"Asia/Seoul",
	"Asia/Shanghai",
	"Asia/Singapore",
	"Asia/Srednekolymsk",
	"Asia/Taipei",
	"Asia/Tashkent",
	"Asia/Tbilisi",
	"Asia/Tehran",
	"Asia/Thimphu",
	"Asia/Tokyo",
	"Asia/Tomsk",
	"Asia/Ulaanbaatar",
	"Asia/Urumqi",
	"Asia/Ust-Nera",
	"Asia/Vientiane",
	"Asia/Vladivostok",
	"Asia/Yakutsk",
	"Asia/Yangon",
	"Asia/Yekaterinburg",
	"Asia/Yerevan",
	"Atlantic/Azores",
	"Atlantic/Bermuda",
	"Atlantic/Canary",
	"Atlantic/Cape_Verde",
	"Atlantic/Faroe",
	"Atlantic/Madeira",
	"Atlantic/Reykjavik",
	"Atlantic/South_Georgia",
	"Atlantic/St_Helena",
	"Atlantic/Stanley",
	"Australia/Adelaide",
	"Australia/Brisbane",
	"Australia/Broken_Hill",
	"Australia/Darwin",
	"Australia/Eucla",
	"Australia/Hobart",
	"Australia/Lindeman",
	"Australia/Lord_Howe",
	"Australia/Melbourne",
	"Australia/Perth",
	"Australia/Sydney",
	"Europe/Amsterdam",
	"Europe/Andorra",
	"Europe/Astrakhan",
	"Europe/Athens",
	"Europe/Belgrade",
	"Europe/Berlin",
	"Europe/Bratislava",
	"Europe/Brussels",
	"Europe/Bucharest",
	"Europe/Budapest",
	"Europe/Busingen",
	"Europe/Chisinau",
	"Europe/Copenhagen",
	"Europe/Dublin",
	"Europe/Gibraltar",
	"Europe/Guernsey",
	"Europe/Helsinki",
	"Europe/Isle_of_Man",
	"Europe/Istanbul",
	"Europe/Jersey",
	"Europe/Kaliningrad",
	"Europe/Kirov",
	"Europe/Kyiv",
	"Europe/Lisbon",
	"Europe/Ljubljana",
	"Europe/London",
	"Europe/Luxembourg",
	"Europe/Madrid",
	"Europe/Malta",
	"Europe/Mariehamn",
	"Europe/Minsk",
	"Europe/Monaco",
	"Europe/Moscow",
	"Europe/Oslo",
	"Europe/Paris",
	"Europe/Podgorica",
	"Europe/Prague",
	"Europe/Riga",
	"Europe/Rome",
	"Europe/Samara",
	"Europe/San_Marino",
	"Europe/Sarajevo",
	"Europe/Saratov",
	"Europe/Simferopol",
	"Europe/Skopje",
	"Europe/Sofia",
	"Europe/Stockholm",
	"Europe/Tallinn",
	"Europe/Tirane",
	"Europe/Ulyanovsk",
	"Europe/Vaduz",
	"Europe/Vatican",
	"Europe/Vienna",
	"Europe/Vilnius",
	"Europe/Volgograd",
	"Europe/Warsaw",
	"Europe/Zagreb",
	"Europe/Zurich",
	"Indian/Antananarivo",
	"Indian/Chagos",
	"Indian/Christmas",
	"Indian/Cocos",
	"Indian/Comoro",
	"Indian/Kerguelen",
	"Indian/Mahe",
	"Indian/Maldives",
	"Indian/Mauritius",
	"Indian/Mayotte",
	"Indian/Reunion",
	"Pacific/Apia",
	"Pacific/Auckland",
	"Pacific/Bougainville",
	"Pacific/Chatham",
	"Pacific/Chuuk",
	"Pacific/Easter",
	"Pacific/Efate",
	"Pacific/Fakaofo",
	"Pacific/Fiji",
	"Pacific/Funafuti",
	"Pacific/Galapagos",
	"Pacific/Gambier",
	"Pacific/Guadalcanal",
	"Pacific/Guam",
	"Pacific/Honolulu",
	"Pacific/Kanton",
	"Pacific/Kiritimati",
	"Pacific/Kosrae",
	"Pacific/Kwajalein",
	"Pacific/Majuro",
	"Pacific/Marquesas",
	"Pacific/Midway",
	"Pacific/Nauru",
	"Pacific/Niue",
	"Pacific/Norfolk",
	"Pacific/Noumea",
	"Pacific/Pago_Pago",
	"Pacific/Palau",
	"Pacific/Pitcairn",
	"Pacific/Pohnpei",
	"Pacific/Port_Moresby",
	"Pacific/Rarotonga",
	"Pacific/Saipan",
	"Pacific/Tahiti",
	"Pacific/Tarawa",
	"Pacific/Tongatapu",
	"Pacific/Wake",
	"Pacific/Wallis",
	"UTC",
}
