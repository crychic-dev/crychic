// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package mxmodel

import (
	"errors"
)

var (
	ErrImagePackMissing  = errors.New("image pack is missing")
	ErrImagePackInvalid  = errors.New("invalid image pack")
	ErrImagePackTooLarge = errors.New("image pack is too large")
)

const (
	ImagePackMediaLimit = 64 << 20
)
