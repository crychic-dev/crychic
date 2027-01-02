// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"crychic/internal/ui/kit"
)

const (
	messageAvatarGap = core.Points(12)

	// Adaptive horizontal insets for chat timelines: tight on narrow/mobile
	// viewports, smoothly ramping on medium desktop widths, and centering a
	// comfortable reading column on wide viewports (AdwClamp style). The right
	// inset carries a slight optical bias (+4pt narrow -> +16pt wide) to
	// balance the 48pt avatar+gap gutter on the left.
	chatPadLeftMin    = core.Points(12)
	chatPadRightMin   = core.Points(16)
	chatPadXRampStart = core.Points(440)
	chatPadXRampEnd   = core.Points(960)
	chatPadLeftMax    = core.Points(20)
	chatPadRightMax   = core.Points(36)
	chatMaxContentW   = chatPadXRampEnd - chatPadLeftMax - chatPadRightMax // 904pt (continuous at ramp end)
	// chatPadTop is the fixed height of the top-of-history status header
	// ("Loading earlier messages…" / "No earlier messages").
	chatPadTop = core.Points(44)
	// chatTypingStripHeight is the height of the typing indicator overlay at the
	// bottom of the timeline. chatPadBottom reserves this space inside the scroll
	// content so the newest message stays clear of the typing bar when at bottom,
	// while the band stays transparent and click-through when nobody is typing.
	chatTypingStripHeight   = core.Points(18)
	chatPadBottom           = core.Points(10) + chatTypingStripHeight
	chatLoadMoreScreens     = core.Points(1.5)
	chatUnreadDividerHeight = core.Points(32)
	chatDayDividerHeight    = core.Points(32)
	// chatPageFraction matches GTK's page_increment: a page step keeps the
	// previous screen's last tenth in view as reading context.
	chatPageFraction = core.Points(0.9)
	// chatMaxAnimatedScreens caps programmatic animated jumps so long cross-window
	// jumps commit in one step instead of churning rows every animation frame.
	chatMaxAnimatedScreens = core.Points(2)
	// chatAvatarStickyInset is how far a group's avatar pins below the viewport top.
	chatAvatarStickyInset = core.Points(8)
)

type chatRowBox struct {
	marginL, marginR core.Points
	padL, padR       core.Points
	radius           core.Points
}

// chatTimelinePad returns the adaptive left/right content insets for a chat
// timeline of width viewport. Zero/negative widths fall back to messageRowPadLeft.
func chatTimelinePad(factor float32, viewport core.Points) (left, right core.Points) {
	if viewport <= 0 {
		p := kit.ScalePt(messageRowPadLeft, factor)
		return p, p
	}
	switch {
	case viewport <= kit.ScalePt(chatPadXRampStart, factor):
		return kit.ScalePt(chatPadLeftMin, factor), kit.ScalePt(chatPadRightMin, factor)
	case viewport <= kit.ScalePt(chatPadXRampEnd, factor):
		t := (viewport - kit.ScalePt(chatPadXRampStart, factor)) / kit.ScalePt(chatPadXRampEnd-chatPadXRampStart, factor)
		l := core.Points(math.Round(float64(kit.ScalePt(chatPadLeftMin, factor) + kit.ScalePt(chatPadLeftMax-chatPadLeftMin, factor)*t)))
		r := core.Points(math.Round(float64(kit.ScalePt(chatPadRightMin, factor) + kit.ScalePt(chatPadRightMax-chatPadRightMin, factor)*t)))
		return l, r
	default:
		extra := core.Points(math.Round(float64((viewport - kit.ScalePt(chatMaxContentW, factor) - kit.ScalePt(chatPadLeftMax+chatPadRightMax, factor)) / 2)))
		return kit.ScalePt(chatPadLeftMax, factor) + extra, kit.ScalePt(chatPadRightMax, factor) + extra
	}
}

// chatRowBoxLayout splits chatTimelinePad into the message row's outer margin,
// inner padding, and corner radius. While messages span the full pane width
// (<= chatPadXRampEnd), rows stay full-bleed with square corners; once clamped
// into a centered column on wide screens, the hover/selection surface is
// symmetrically centered (matching the composer) with extra inner right padding
// to balance the left avatar gutter.
func chatRowBoxLayout(factor float32, viewport core.Points) chatRowBox {
	padL, padR := chatTimelinePad(factor, viewport)
	if viewport <= kit.ScalePt(chatPadXRampEnd, factor) {
		return chatRowBox{padL: padL, padR: padR}
	}
	margin := core.Points(math.Round(float64((padL+padR)/2))) - kit.ScalePt(20, factor)
	return chatRowBox{
		marginL: margin,
		marginR: margin,
		padL:    padL - margin,
		padR:    padR - margin,
		radius:  kit.ScalePt(8, factor),
	}
}

func (a *App) chatViewportW() core.Points {
	if a.chatView == nil || a.chatView.viewportWidth == nil {
		return 0
	}
	return a.chatView.viewportWidth.Get()
}

func (a *App) chatTimelinePadLeft() core.Points {
	left, _ := chatTimelinePad(a.uiScale(), a.chatViewportW())
	return left
}

func (a *App) chatComposerSideInset() core.Points {
	w := a.chatViewportW()
	if w <= 0 {
		return a.uiPt(composerSideInset)
	}
	if box := chatRowBoxLayout(a.uiScale(), w); box.marginL > 0 || box.marginR > 0 {
		return core.Points(math.Round(float64((box.marginL + box.marginR) / 2)))
	}
	padL, padR := chatTimelinePad(a.uiScale(), w)
	return core.Points(math.Round(float64((padL + padR) / 2)))
}

func messageContentWidth(factor float32, viewport core.Points) core.Points {
	padL, padR := chatTimelinePad(factor, viewport)
	return max(0, viewport-padL-padR-kit.ScalePt(messageAvatarSize+messageAvatarGap, factor))
}

func reactionHeight(windowScale, textScale float32) core.Points {
	return max(kit.ScalePt(24, windowScale), kit.TextPt(windowScale, 18, textScale)+kit.ScalePt(6, windowScale))
}
