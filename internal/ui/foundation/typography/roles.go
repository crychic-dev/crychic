// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package typography defines logical text roles. The platform applies
// its text scale and chooses the font family.
package typography

import "github.com/nsgo-dev/nsgo/core"

type Role core.Points

const (
	Caption Role = 12
	Body    Role = 15
	Heading Role = 16
	Title   Role = 21
)

func (role Role) Size() core.Points { return core.Points(role) }

func (role Role) Style() core.Style {
	s := core.Style{FontSize: role.Size()}
	switch role {
	case Heading:
		s.FontWeight = core.FontWeightSemibold
	case Title:
		s.FontWeight = core.FontWeightBold
	}
	return s
}
