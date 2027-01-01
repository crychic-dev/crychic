// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"strings"
	"unicode"
)

var ErrThreePIDUnbindUnsupported = errors.New("server does not support unbinding this address")

var ErrInvalidEmail = errors.New("enter a valid email address")

func NormalizeEmailAddress(raw string) (string, bool) {
	addr := strings.TrimSpace(raw)
	local, domain, ok := strings.Cut(addr, "@")
	if !ok || local == "" || strings.IndexFunc(addr, unicode.IsSpace) >= 0 || strings.Contains(domain, "@") ||
		!strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return "", false
	}
	return local + "@" + strings.ToLower(domain), true
}

func LooksLikeEmail(raw string) bool {
	_, ok := NormalizeEmailAddress(raw)
	return ok
}

// e164MinDigits and e164MaxDigits bound an international phone number,
// country code included.
const (
	e164MinDigits = 7
	e164MaxDigits = 15
)

// ParseThreePIDQuery reads raw as the email address or international phone
// number someone types to find a person, for LookupThreePID. A phone number
// starts with "+" and may group its digits with spaces, dashes, dots or
// parentheses; it comes back as an MSISDN.
func ParseThreePIDQuery(raw string) (ThreePID, bool) {
	q := strings.TrimSpace(raw)
	if addr, ok := NormalizeEmailAddress(q); ok {
		return ThreePID{Medium: ThreePIDEmail, Address: addr}, true
	}
	rest, ok := strings.CutPrefix(q, "+")
	if !ok {
		return ThreePID{}, false
	}
	digits := make([]byte, 0, len(rest))
	for i := 0; i < len(rest); i++ {
		switch c := rest[i]; {
		case c >= '0' && c <= '9':
			digits = append(digits, c)
		case c == ' ' || c == '-' || c == '.' || c == '(' || c == ')':
		default:
			return ThreePID{}, false
		}
	}
	if len(digits) < e164MinDigits || len(digits) > e164MaxDigits || digits[0] == '0' {
		return ThreePID{}, false
	}
	return ThreePID{Medium: ThreePIDPhone, Address: string(digits)}, true
}
