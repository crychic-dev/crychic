// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package icons

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestGlyphScale(t *testing.T) {
	svg := core.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="16" viewBox="0 0 32 16"><path d="M0 0H32V16H0Z"/></svg>`))
	for _, initial := range []float32{1, 1.6} {
		a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			icon := Glyph(cx, svg, 20, func() core.Color { return core.RGB(0) })
			icon.TestID = "sample"
			return core.View{Children: []core.Node{icon}}
		}, nsgotest.Environment(core.Environment{FontScale: initial}))
		id := a.Find("id:sample").ID
		check := func(scale float32) {
			v := a.Find("id:sample")
			want := core.Points(scale) * 20
			if v.ID != id || v.Frame.Size.Width != 2*want || v.Frame.Size.Height != want {
				t.Fatalf("scale %v: %v", scale, v.Frame)
			}
		}
		check(initial)
		for _, scale := range []float32{1.6, 1} {
			a.SetEnvironment(core.Environment{FontScale: scale, PixelRatio: 2})
			check(scale)
		}
	}
}
