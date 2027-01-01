// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
	"strconv"
	"strings"
)

var (
	ErrImagePackShortcodeTaken   = errors.New("image pack shortcode already exists")
	ErrImagePackShortcodeInvalid = errors.New("invalid image pack shortcode")
	ErrImagePackNotImage         = errors.New("image pack media is not an image")
)

// maxShortcodeBytes is the longest shortcode the Matrix grammar allows.
const maxShortcodeBytes = 100

// ValidImagePackShortcode reports whether shortcode follows the Matrix
// shortcode grammar, which packs Crychic writes keep to: 1 to 100 ASCII
// letters, digits, "-" and "_".
func ValidImagePackShortcode(shortcode string) bool {
	if shortcode == "" || len(shortcode) > maxShortcodeBytes {
		return false
	}
	for i := range len(shortcode) {
		if !shortcodeByte(shortcode[i]) {
			return false
		}
	}
	return true
}

func shortcodeByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_'
}

// SuggestImagePackShortcode turns raw, such as a file name, into a valid
// shortcode: every run of other characters becomes one "_". It is "" when
// raw has no character the grammar allows.
func SuggestImagePackShortcode(raw string) string {
	var b strings.Builder
	sep := false
	for i := range len(raw) {
		if c := raw[i]; shortcodeByte(c) && c != '_' {
			if sep && b.Len() > 0 {
				b.WriteByte('_')
			}
			b.WriteByte(c)
			sep = false
		} else {
			sep = true
		}
	}
	s := b.String()
	if len(s) > maxShortcodeBytes {
		s = strings.TrimRight(s[:maxShortcodeBytes], "_")
	}
	return s
}

// InvalidShortcodeError names a shortcode outside the Matrix grammar in a
// pack being imported.
type InvalidShortcodeError struct{ Shortcode string }

func (e *InvalidShortcodeError) Error() string {
	return "invalid image pack shortcode " + strconv.Quote(e.Shortcode)
}

func (e *InvalidShortcodeError) Is(target error) bool { return target == ErrImagePackShortcodeInvalid }

const (
	ImagePackUsageSticker  = "sticker"
	ImagePackUsageEmoticon = "emoticon"
)
