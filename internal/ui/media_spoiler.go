// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/matrix/mxmedia"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

// An edit can replace the media at the same gallery position.
type spoilerKey struct {
	room id.RoomID
	item string
	mxc  id.ContentURIString
}

func (item attachment) spoilerKey() spoilerKey {
	m := item.parent
	mxc := m.MediaMXC
	if len(m.Gallery) > 0 {
		mxc = m.Gallery[item.index].MXC
	}
	return spoilerKey{m.RoomID, item.key(), mxc}
}

func (a *App) spoilerHidden(item attachment) bool {
	m := item.parent
	if m == nil {
		return false
	}
	marked := m.MediaSpoiler.Marked
	if len(m.Gallery) > 0 {
		marked = m.Gallery[item.index].Spoiler.Marked
	}
	return marked && !a.revealedSpoilers.Get(item.spoilerKey())
}

func (a *App) pictureShown(item attachment) bool {
	m := item.message()
	if m != nil && m.MediaSpoiler.Marked {
		return !a.spoilerHidden(item)
	}
	return a.mediaShown(m)
}

func (a *App) revealAttachment(item attachment) {
	if a.spoilerHidden(item) {
		a.revealedSpoilers.Set(item.spoilerKey(), true)
		return
	}
	a.revealMedia(item.message())
}

// The DC coefficient is the mean sRGB colour. Never use remote detail
// coefficients to decide how much of a hidden picture can be recognised.
func spoilerTint(hash string, fallback core.Color) core.Color {
	const digits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz#$%*+,-.:;=?@[]^_{|}~"
	if len(hash) < 6 || len(hash) > 166 {
		return fallback
	}
	var rgb uint32
	for i := 2; i < 6; i++ {
		v := strings.IndexByte(digits, hash[i])
		if v < 0 {
			return fallback
		}
		rgb = rgb*83 + uint32(v)
	}
	if rgb > 0xffffff {
		return fallback
	}
	return core.RGB(rgb)
}

func spoilerColors(p theme.Roles, warning state.MediaSpoiler, picture *mxmedia.Image) [4]core.Color {
	base := nsui.Mix(p.Card, p.Text, 0.10)
	tint := spoilerTint(warning.BlurHash, base)
	colors := [4]core.Color{tint, tint, tint, tint}
	if picture == nil || picture.RGBA == nil {
		return colors
	}
	img := picture.RGBA
	b := img.Bounds()
	// Average a fixed grid in each quadrant. Only these four colours
	// reach the renderer, even when the real thumbnail is in memory.
	for i := range colors {
		var r, g, blue, a uint32
		for y := range 8 {
			for x := range 8 {
				c := img.RGBAAt(b.Min.X+((i%2)*16+2*x+1)*b.Dx()/32, b.Min.Y+((i/2)*16+2*y+1)*b.Dy()/32)
				r += uint32(c.R)
				g += uint32(c.G)
				blue += uint32(c.B)
				a += uint32(c.A)
			}
		}
		if a > 0 {
			colors[i] = core.RGB((r*255/a)<<16 | (g*255/a)<<8 | blue*255/a)
		}
	}
	return colors
}

var frostProgram = core.MustCompileShader(`package main

var Ground, TL, TR, BL, BR vec3
var Center vec2
var Reveal float

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	tint := mix(mix(TL,TR,uv.x),mix(BL,BR,uv.x),uv.y)
	grain := fract(52.982 * fract(dot(floor(pos), vec2(0.06711056,0.00583715)))) - 0.5
	color := mix(Ground,tint,0.35) + vec3(0.036*grain+0.025*(0.5-uv.y))
	center := Center
	if center.x < 0 {center = size*0.5}
	radius := length(max(center,size-center))
	edge := max(12.0, radius*0.26)
	d := distance(pos,center) + grain*edge*0.12
	alpha := smoothstep(-edge,edge,d-mix(-1.1*edge,radius+1.1*edge,Reveal))
	return vec4(color*alpha,alpha)
}
`)

func (a *App) spoilerVeil(cx *core.Scope, itemAt func() attachment, current func() *mxmedia.Image, origin *core.Signal[core.Point]) core.Node {
	progress := core.NewAnimatedValue(cx, 0)
	cx.OnExit(func(done func()) {
		if origin.GetUntracked().Y < 0 || cx.Env().ReduceMotion() || a.chatView != nil && a.chatView.IsMotionHeld() {
			done()
			return
		}
		cx.StartAnimation(core.Timing(progress, 1, core.TimingConfig{Duration: kit.MotionPane, Easing: core.BezierEasing(spoilerCurve)}), func(bool) { done() })
	})
	warning := func() state.MediaSpoiler {
		if m := itemAt().message(); m != nil {
			return m.MediaSpoiler
		}
		return state.MediaSpoiler{}
	}
	return core.View{
		Style: core.Style{
			Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Width: core.Pct(100), Height: core.Pct(100),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, PointerEvents: core.PointerEventsNone,
			Hover: &core.Style{Opacity: core.Alpha(0.92)}, Transition: kit.TransitionBgOpacity(),
		},
		Children: []core.Node{
			core.Shader{Style: core.Style{Position: core.Absolute, Width: core.Pct(100), Height: core.Pct(100)}, Program: frostProgram, UniformsFunc: func() core.Uniforms {
				p := a.roles()
				colors := spoilerColors(p, warning(), current())
				pt := origin.Get()
				return core.Uniforms{"Ground": nsui.Mix(p.Card, p.Text, 0.10), "TL": colors[0], "TR": colors[1], "BL": colors[2], "BR": colors[3], "Center": []float64{float64(pt.X), float64(pt.Y)}, "Reveal": progress}
			}},
			core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6), Padding: core.All(kit.Pt(cx, 6)), Animated: &core.AnimatedStyle{Opacity: core.Interpolate(progress, core.Interpolation{Input: []float64{0, 0.45, 1}, Output: []float64{1, 0, 0}})}}, Children: []core.Node{
				core.Icon{SVG: lucide.EyeOff(), Style: core.Style{FontSize: kit.Pt(cx, 21), Color: theme.ColorText}},
				core.Show{When: func() bool { return warning().Reason != "" }, Then: func(*core.Scope) core.Node {
					return core.Text{ContentFunc: func() string { return warning().Reason }, MaxLines: 2, Style: core.Style{FontSize: kit.Pt(cx, 13), Color: theme.ColorText, TextAlign: core.TextAlignCenter}}
				}},
			}},
		},
	}
}

func (a *App) spoilerGuard(itemAt func() attachment, content func(*core.Scope) core.Node) core.Node {
	return core.Show{When: func() bool { return a.spoilerHidden(itemAt()) }, Else: content, Then: func(cx *core.Scope) core.Node {
		return core.View{LabelFunc: func() string { return spoilerLabel(cx, itemAt().message()) }, OnPress: func(core.PressEvent) { a.revealAttachment(itemAt()) },
			Style:    core.Style{Height: core.Pt(kit.Pt(cx, galleryFileHeight)), MinWidth: core.Pt(kit.Pt(cx, 160)), Position: core.Relative, Overflow: core.Hidden, CornerRadius: kit.Pt(cx, 10), Background: theme.ColorCard},
			Children: []core.Node{a.spoilerVeil(cx, itemAt, func() *mxmedia.Image { return nil }, core.NewSignal(cx, core.Point{X: -1}))},
		}
	}}
}

func spoilerLabel(cx *core.Scope, m *state.Message) string {
	if m.MediaSpoiler.Reason != "" {
		return m.MediaSpoiler.Reason
	}
	return locales.MediaRevealSpoiler(cx)
}
