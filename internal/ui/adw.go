// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base/dragdrop"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/mobile"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// adwActionRow renders a GNOME HIG AdwActionRow inside a boxed list.
func (a *App) adwActionRow(cx *core.Scope, title string, subtitle func() string, suffix core.Node, onPress func()) core.Node {
	return kit.PrefixedActionRow(cx, nil, func() string { return title }, subtitle, suffix, onPress)
}

const touchDragHoldDelay = 400 * time.Millisecond

// dragActivation requires a long press before dragging on mobile/touch so
// direct finger movement scrolls or swipes instead of starting a reorder drag.
func dragActivation(cx *core.Scope) dragdrop.Activation {
	if kit.IsMobilePlatform(cx) {
		return dragdrop.AfterLongPress
	}
	return dragdrop.AfterMove
}

// attachTouchDragArmHaptic plays a long-press haptic when a touch-held
// dragdrop.Source arms for dragging (for sources without a context menu that
// already plays the long-press haptic).
func attachTouchDragArmHaptic(cx *core.Scope, view *core.View, delay time.Duration) {
	if delay <= 0 {
		delay = touchDragHoldDelay
	}
	const slop = core.Points(4)
	var origin core.Point
	hold := kit.NewScopeTimer(cx)
	prev := view.OnTouchCapture
	view.OnTouchCapture = func(e core.TouchEvent) {
		switch e.Phase {
		case core.TouchStart:
			hold.Cancel()
			if len(e.Touches) == 1 {
				origin = e.Touches[0].PagePosition
				hold.After(delay, func() {
					mobile.PlayHaptic(cx, mobile.HapticHeavy)
				})
			}
		case core.TouchMove:
			if hold.Active() && len(e.Touches) == 1 {
				at := e.Touches[0].PagePosition
				dx, dy := at.X-origin.X, at.Y-origin.Y
				if dx*dx+dy*dy >= slop*slop {
					hold.Cancel()
				}
			}
		case core.TouchEnd, core.TouchCancel:
			hold.Cancel()
		}
		if prev != nil {
			prev(e)
		}
	}
}

type adwAvatarStackItem struct {
	Key        string
	AvatarMXC  id.ContentURIString
	Abbr       string
	ColorIndex int
}

// adwAvatarStack renders overlapping circular mini-avatars with an optional
// "+N" overflow pill badge, matching the read-receipt stack style.
func (a *App) adwAvatarStack(
	cx *core.Scope,
	items []adwAvatarStackItem,
	totalCount int,
	maxShown int,
	ringColor func() core.Color,
) core.Node {
	if maxShown <= 0 {
		maxShown = 3
	}
	shown := items[:min(len(items), maxShown)]
	overflow := max(totalCount, len(items)) - len(shown)

	var ringStyle func() core.Style
	if ringColor != nil {
		ringStyle = func() core.Style { return core.Style{BorderColor: ringColor()} }
	}
	children := make([]core.Node, 0, len(shown)+1)
	for i, item := range shown {
		style := core.Style{
			Width:        core.Pt(kit.Pt(cx, 19)),
			Height:       core.Pt(kit.Pt(cx, 19)),
			CornerRadius: kit.Pt(cx, 999),
			BorderWidth:  kit.Pt(cx, 1.5),
			BorderColor:  theme.ColorCard,
			Overflow:     core.Hidden,
		}
		if i > 0 {
			style.Margin.Left = kit.Pt(cx, -4)
		}
		children = append(children, core.View{
			Style:     style,
			StyleFunc: ringStyle,
			Children: []core.Node{
				a.adwAvatar(
					cx,
					func() id.ContentURIString { return item.AvatarMXC },
					func() string { return item.Abbr },
					func() int { return item.ColorIndex },
					kit.Pt(cx, 16), kit.Pt(cx, 999), kit.Pt(cx, 9),
				),
			},
		})
	}
	if overflow > 0 {
		overflowText := fmt.Sprintf("+%d", overflow)
		children = append(children, core.View{
			Style: core.Style{
				Height:         core.Pt(kit.Pt(cx, 19)),
				Padding:        kit.EdgesXY(kit.Pt(cx, 6), 0),
				Margin:         core.Edges{Left: kit.Pt(cx, 4)},
				CornerRadius:   kit.Pt(cx, 999),
				Background:     theme.ColorFill,
				BorderWidth:    1,
				BorderColor:    theme.ColorBorder,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
			},
			Children: []core.Node{
				core.Text{
					Content: overflowText,
					Style: core.Style{
						Color:      theme.ColorTextMuted,
						FontSize:   kit.Pt(cx, 10.5),
						FontWeight: core.FontWeightSemibold,
					},
				},
			},
		})
	}
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			FlexShrink: core.NoShrink,
		},
		Children: children,
	}
}

// adwRoleShieldBadge renders a compact monochrome shield icon for room admins
// (>= 100) and moderators (50–99), differentiated via its localized tooltip.
func (a *App) adwRoleShieldBadge(cx *core.Scope, levelFn func() int) core.Node {
	roleLabel := func() string {
		return format.PowerLevelRole(locales.For(cx), levelFn())
	}
	return core.View{
		LabelFunc: roleLabel,
		Tooltip:   kit.Tooltip(roleLabel),
		StyleFunc: func() core.Style { return kit.InlineBadgeStyle(levelFn() >= 50) },
		Children: []core.Node{
			core.Icon{
				SVG: lucide.Shield(),
				Style: core.Style{
					FontSize:   kit.Pt(cx, 12),
					Color:      theme.ColorTextMuted,
					FlexShrink: core.NoShrink,
				},
			},
		},
	}
}
