// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package richedit

import (
	"github.com/caelyreth/untie"
	"github.com/firede/limu"
	limudiagram "github.com/firede/limu/diagram"
	"github.com/firede/limu/layout"
)

const (
	MermaidLanguage = "mermaid"
	// diagramMaxSide keeps a canvas within what every platform can back.
	diagramMaxSide = 6000
)

var (
	formulaLimits = untie.Limits{
		MaxSourceBytes:     8 << 10,
		MaxMacroExpansions: 1_000,
		MaxExpandedTokens:  20_000,
	}
	diagramLimits = limudiagram.Options{Limit: 8_000, MaxEdges: 300}
)

func DrawableFormula(tex string, mode untie.Mode) bool {
	return !untie.ParseTeX(tex, mode, untie.ParseOptions{Limits: formulaLimits}).HasErrors()
}

func DrawableDiagram(source string) bool {
	d, err := limu.Parse(source, diagramLimits)
	if err != nil {
		return false
	}
	scene, err := d.Layout(&layout.Options{NoLinks: true, NoImages: true})
	if err != nil {
		return false
	}
	return max(scene.Width, scene.Height) <= diagramMaxSide
}
