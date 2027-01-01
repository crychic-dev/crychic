// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata"
)

// ParseTimeZone validates an IANA Time Zone Database identifier (MSC4175 / Matrix v1.16)
// and returns its *time.Location. Empty values, Go's "Local" pseudo-location,
// whitespace-padded strings, and path-like names are rejected.
func ParseTimeZone(raw string) (*time.Location, bool) {
	if raw == "" || raw == "Local" || strings.TrimSpace(raw) != raw {
		return nil, false
	}
	if strings.HasPrefix(raw, "/") || strings.Contains(raw, "..") || strings.ContainsAny(raw, "\\\x00") {
		return nil, false
	}
	loc, err := time.LoadLocation(raw)
	if err != nil || loc == nil {
		return nil, false
	}
	return loc, true
}

// FormatUTCOffset formats a UTC offset in seconds as "UTC", "UTC+9", "UTC-5",
// or "UTC+5:30".
func FormatUTCOffset(offsetSec int) string {
	if offsetSec == 0 {
		return "UTC"
	}
	sign := "+"
	if offsetSec < 0 {
		sign = "-"
		offsetSec = -offsetSec
	}
	hours := offsetSec / 3600
	mins := (offsetSec % 3600) / 60
	if mins == 0 {
		return fmt.Sprintf("UTC%s%d", sign, hours)
	}
	return fmt.Sprintf("UTC%s%d:%02d", sign, hours, mins)
}

// DetectSystemTimeZone returns the host's IANA time zone name when it can be
// determined cleanly, or "" when unknown (for example in minimal containers).
func DetectSystemTimeZone() string {
	return detectSystemTimeZone(
		os.Getenv("TZ"),
		time.Local.String(),
		filepath.EvalSymlinks,
		os.Readlink,
		os.ReadFile,
	)
}

func detectSystemTimeZone(
	tzEnv string,
	localName string,
	evalSymlinks func(string) (string, error),
	readLink func(string) (string, error),
	readFile func(string) ([]byte, error),
) string {
	if tz := strings.TrimSpace(tzEnv); tz != "" {
		if path, ok := strings.CutPrefix(tz, ":"); ok {
			if name := timeZoneFromPath(path, evalSymlinks, readLink); name != "" {
				return name
			}
		} else if _, ok := ParseTimeZone(tz); ok {
			return tz
		}
	}
	if _, ok := ParseTimeZone(localName); ok {
		return localName
	}
	if name := timeZoneFromPath("/etc/localtime", evalSymlinks, readLink); name != "" {
		return name
	}
	if readFile != nil {
		if data, err := readFile("/etc/timezone"); err == nil {
			if tz := strings.TrimSpace(string(data)); tz != "" {
				if _, ok := ParseTimeZone(tz); ok {
					return tz
				}
			}
		}
	}
	return ""
}

func timeZoneFromPath(
	path string,
	evalSymlinks func(string) (string, error),
	readLink func(string) (string, error),
) string {
	if path == "" {
		return ""
	}
	if evalSymlinks != nil {
		if resolved, err := evalSymlinks(path); err == nil {
			if name := extractZoneinfoName(resolved); name != "" {
				return name
			}
		}
	}
	if readLink != nil {
		if target, err := readLink(path); err == nil {
			if name := extractZoneinfoName(target); name != "" {
				return name
			}
		}
	}
	return extractZoneinfoName(path)
}

func extractZoneinfoName(path string) string {
	normalized := strings.ReplaceAll(path, "\\", "/")
	const marker = "/zoneinfo/"
	idx := strings.LastIndex(normalized, marker)
	if idx < 0 {
		return ""
	}
	candidate := strings.TrimPrefix(normalized[idx+len(marker):], "/")
	if trimmed, ok := strings.CutPrefix(candidate, "posix/"); ok {
		candidate = trimmed
	} else if trimmed, ok := strings.CutPrefix(candidate, "right/"); ok {
		candidate = trimmed
	}
	if _, ok := ParseTimeZone(candidate); !ok {
		return ""
	}
	return candidate
}
