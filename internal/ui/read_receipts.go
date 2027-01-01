// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
)

const (
	maxVisibleReceipts         = 3
	trailingMetaGap            = core.Points(12)
	trailingMetaInlineGap      = core.Points(24)
	trailingMetaMaxShrinkRatio = 0.15
	trailingSpacerCustomName   = "crychic-trailing-meta-spacer"
)

type trailingMetaMode uint8

const (
	trailingMetaBeside trailingMetaMode = iota
	trailingMetaInline
	trailingMetaBelow
)

// trailingMetaFitsBeside reports whether placing trailingMeta (of width need,
// including its gap) beside content whose natural width is natW inside avail
// shrinks the content by at most trailingMetaMaxShrinkRatio.
func trailingMetaFitsBeside(avail, natW, need core.Points) bool {
	if avail <= 0 {
		return true
	}
	if natW <= 0 || natW > avail {
		natW = avail
	}
	if natW+need <= avail {
		return true
	}
	rem := avail - need
	if rem <= 0 {
		return false
	}
	return (natW-rem)/natW <= trailingMetaMaxShrinkRatio
}

// estimateTrailingMetaWidth estimates trailingMeta's rendered width before
// OnLayout reports its exact measurement, avoiding a first-frame jump.
func estimateTrailingMetaWidth(factor float32, m *state.Message, compact bool) core.Points {
	if m == nil {
		return 0
	}
	var w core.Points
	if n := len(m.Receipts); n > 0 {
		vis := min(n, maxVisibleReceipts)
		w += scalePt(6, factor) + scalePt(17, factor) + core.Points(vis-1)*scalePt(13, factor)
		if n > maxVisibleReceipts {
			w += scalePt(34, factor)
		}
	}
	if compact && (m.IsEdited || m.IsPending) && !m.IsRedacted {
		if w > 0 {
			w += scalePt(trailingMetaGap, factor)
		}
		w += scalePt(44, factor)
	}
	return w
}

// trailingMetaContentNaturalWidth returns the preferred width of non-text
// bottom content (such as an image or card) before any shrinking, or avail for
// full-width blocks.
func (a *App) trailingMetaContentNaturalWidth(m *state.Message, avail core.Points, hasLinkPreview bool) core.Points {
	if m == nil || avail <= 0 {
		return avail
	}
	if hasLinkPreview {
		return min(avail, a.uiPt(360))
	}
	if showMessageBodyText(m) && !m.IsIgnored && !m.IsRedacted {
		// Bottom content is a full-width non-paragraph text block (e.g. code
		// block, blockquote, list); drop trailingMeta below rather than
		// shrinking media above it.
		return avail
	}
	if len(m.Gallery) > 0 {
		return galleryLayoutMetrics(a.uiScale(), a.chatImageScaleFactor(), a.chatTextScaleFactor(), avail).width
	}
	if isImageMessage(m) || isVideoMessage(m) {
		w, _ := inlineImageBoxSizeScaled(a.uiScale(), m.MediaWidth, m.MediaHeight, m.IsSticker, a.chatImageScaleFactor(), avail)
		return w
	}
	if isAttachmentMessage(m) || isVoiceMessage(m) || isLocationMessage(m) || isPollMessage(m) {
		return min(avail, a.uiPt(360))
	}
	return avail
}

func documentEndsInParagraph(doc textview.Document) bool {
	if len(doc.Footnotes) > 0 || len(doc.Blocks) == 0 {
		return false
	}
	_, ok := doc.Blocks[len(doc.Blocks)-1].(textview.Paragraph)
	return ok
}

func appendTrailingSpacer(doc textview.Document) textview.Document {
	if !documentEndsInParagraph(doc) {
		return doc
	}
	blocks := slices.Clone(doc.Blocks)
	last, ok := blocks[len(blocks)-1].(textview.Paragraph)
	if !ok {
		return doc
	}
	content := make([]textview.Inline, len(last.Content)+1)
	copy(content, last.Content)
	content[len(last.Content)] = textview.Custom{Name: trailingSpacerCustomName}
	last.Content = content
	blocks[len(blocks)-1] = last
	doc.Blocks = blocks
	return doc
}

// readReceiptsPopover makes a message's read receipt stack open the list of
// users whose read position stops at that message.
func (a *App) readReceiptsPopover(cx *core.Scope, msgAt func() *state.Message, receipts func() []state.Receipt, stack core.Node) core.Node {
	open := core.NewSignal(cx, false)
	roomID := func() id.RoomID {
		if m := msgAt(); m != nil && m.RoomID != "" {
			return m.RoomID
		}
		return a.selectedRoom.Get()
	}
	title := func() string { return locales.ReceiptsReadBy(cx, strconv.Itoa(len(receipts()))) }

	return core.Show{When: func() bool { return len(receipts()) > 0 }, Then: func(cx *core.Scope) core.Node {
		return base.Popover{
			Open:         open.Get,
			OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
			// Small scrolls carry the list along with the stack; once the stack
			// scrolls out of sight the list would pin to the viewport edge, so it
			// closes instead.
			OnPosition: func(p core.OverlayPosition) {
				if p.AnchorHidden {
					open.Set(false)
				}
			},
			Placement:     core.PlaceTop,
			Align:         core.AlignEnd,
			Offset:        uiPt(cx, 4),
			Margin:        uiPt(cx, 8),
			LabelFunc:     title,
			TestID:        "read-receipts",
			Tooltip:       a.tooltipFunc(title),
			StartingStyle: popoverEnterStyle(cx, motionFromBelow),
			EndingStyle:   popoverExitStyle(),
			PopupStyleFunc: func() core.Style {
				p := a.roles()
				return core.Style{
					Padding:      core.All(uiPt(cx, 6)),
					Gap:          uiPt(cx, 2),
					CornerRadius: uiPt(cx, 10),
					Background:   p.Popover,
					BorderWidth:  1,
					BorderColor:  p.Border,
					FontFamily:   a.effectiveUIFontFamilyOverride(),
					Shadows:      []core.BoxShadow{{Offset: core.Point{Y: uiPt(cx, 6)}, Blur: uiPt(cx, 18), Color: p.Shadow}},
					Transition:   motionTransitionPopover(),
				}
			},
			StyleFunc: func() core.Style {
				return core.Style{
					Padding:       edgesXY(uiPt(cx, 3), uiPt(cx, 2)),
					CornerRadius:  uiPt(cx, 999),
					Cursor:        core.CursorPointer,
					PointerEvents: a.messageContentPointerEvents(),
					Hover:         &core.Style{Background: a.roles().Hover},
				}
			},
			Trigger: stack,
			Children: []core.Node{
				core.Text{
					ContentFunc: title,
					Style: core.Style{
						FontSize:   uiPt(cx, 11.5),
						FontWeight: core.FontWeightSemibold,
						Color:      theme.ColorTextMuted,
						Padding:    edgesXY(uiPt(cx, 10), uiPt(cx, 4)),
					},
				},
				core.Scroll{
					Style: core.Style{MaxHeight: core.Pt(uiPt(cx, 240)), MinWidth: core.Pt(uiPt(cx, 220)), MaxWidth: core.Pt(uiPt(cx, 280))},
					Children: []core.Node{
						core.Each(receipts, func(r state.Receipt) id.UserID { return r.UserID }, func(cx *core.Scope, item func() state.Receipt, _ func() int) core.Node {
							return a.readReceiptRow(cx, item, func() {
								open.Set(false)
								a.openUserDetails(cx, item().UserID, roomID())
							})
						}),
					},
				},
			},
		}
	}}
}

func (a *App) readReceiptRow(cx *core.Scope, item func() state.Receipt, onPress func()) core.Node {
	name := func() string {
		if r := item(); r.Display != "" {
			return r.Display
		}
		return string(item().UserID)
	}
	return core.View{
		TestID:    "read-receipt-" + string(item().UserID),
		LabelFunc: name,
		OnPress:   func(core.PressEvent) { onPress() },
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			MinHeight:    core.Pt(uiPt(cx, 32)),
			Padding:      edgesXY(uiPt(cx, 8), uiPt(cx, 3)),
			Gap:          uiPt(cx, 8),
			CornerRadius: uiPt(cx, 7),
			Cursor:       core.CursorPointer,
			Hover:        &core.Style{Background: theme.ColorHover},
			Active:       &core.Style{Background: theme.ColorActive},
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexShrink: core.NoShrink},
				Children: []core.Node{
					a.adwAvatar(
						cx,
						func() id.ContentURIString { return item().AvatarMXC },
						func() string { return item().Abbr },
						func() int { return item().ColorIndex },
						uiPt(cx, 22), uiPt(cx, 999), uiPt(cx, 9.5),
					),
				},
			},
			core.Text{
				ContentFunc: name,
				MaxLines:    1,
				Style:       core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: uiPt(cx, 13), Color: theme.ColorText},
			},
			core.Text{
				ContentFunc: func() string { return formatSidebarTimestamp(locales.For(cx), item().Timestamp) },
				MaxLines:    1,
				Style:       core.Style{FlexShrink: core.NoShrink, FontSize: uiPt(cx, 11.5), Color: theme.ColorTextSubtle},
			},
		},
	}
}

// receiptArrivalStyle fades and grows a message's receipt stack in when the
// first receipt reaches a message already on screen. The row owns it: the stack
// mounts with its first receipt, and a recycled row also mounts one for a
// message that was read before.
func (a *App) receiptArrivalStyle(cx *core.Scope, msgAt func() *state.Message) *core.AnimatedStyle {
	type readState struct {
		event id.EventID
		read  bool
	}
	current := core.NewMemo(cx, func() readState {
		m := msgAt()
		if m == nil {
			return readState{}
		}
		return readState{m.EventID, len(m.Receipts) > 0}
	})
	progress := core.NewAnimatedValue(cx, 1)
	previous := core.Untracked(cx, current.Get)
	cx.Effect(func() {
		cur := current.Get()
		arrived := cur.read && !previous.read && cur.event == previous.event
		previous = cur
		cx.Untrack(func() {
			if !arrived || cx.Env().ReduceMotion() || a.chatView != nil && a.chatView.IsMotionHeld() {
				progress.Set(1)
				return
			}
			progress.Set(0)
			cx.StartAnimation(core.Timing(progress, 1, core.TimingConfig{Duration: motionMicro, Easing: core.BezierEasing(snappyCurve)}), nil)
		})
	})
	return &core.AnimatedStyle{
		Opacity: progress,
		Scale:   core.Interpolate(progress, core.Interpolation{Input: []float64{0, 1}, Output: []float64{0.9, 1}}),
	}
}

func (a *App) inlineReadReceipts(cx *core.Scope, receipts func() []state.Receipt, arrival *core.AnimatedStyle) core.Node {
	children := make([]core.Node, 0, maxVisibleReceipts+1)
	for i := range maxVisibleReceipts {
		item := func() state.Receipt {
			if rs := receipts(); i < len(rs) {
				return rs[i]
			}
			return state.Receipt{}
		}
		children = append(children, core.View{
			StyleFunc: func() core.Style {
				if i >= len(receipts()) {
					return core.Style{Display: core.DisplayNone}
				}
				marginLeft := core.Points(0)
				if i > 0 {
					marginLeft = uiPt(cx, -4)
				}
				return core.Style{
					Width:        core.Pt(uiPt(cx, 17)),
					Height:       core.Pt(uiPt(cx, 17)),
					CornerRadius: uiPt(cx, 999),
					BorderWidth:  uiPt(cx, 1.5),
					BorderColor:  theme.ColorView,
					Margin:       core.Edges{Left: marginLeft},
					Overflow:     core.Hidden,
				}
			},
			Children: []core.Node{
				a.adwAvatar(
					cx,
					func() id.ContentURIString { return item().AvatarMXC },
					func() string { return item().Abbr },
					func() int { return item().ColorIndex },
					uiPt(cx, 14), uiPt(cx, 999), uiPt(cx, 8.5),
				),
			},
		})
	}
	children = append(children, core.Show{
		When: func() bool {
			return len(receipts()) > maxVisibleReceipts
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				StyleFunc: func() core.Style {
					p := a.roles()
					return core.Style{
						Height:         core.Pt(max(uiPt(cx, 17), a.chatTextPt(uiPt(cx, 17)))),
						Padding:        edgesXY(uiPt(cx, 5), 0),
						Margin:         core.Edges{Left: uiPt(cx, 3)},
						CornerRadius:   uiPt(cx, 999),
						Background:     p.Card,
						BorderWidth:    1,
						BorderColor:    p.Border,
						AlignItems:     core.AlignCenter,
						JustifyContent: core.JustifyCenter,
					}
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							if n := len(receipts()); n > maxVisibleReceipts {
								return fmt.Sprintf("+%d", n-maxVisibleReceipts)
							}
							return ""
						},
						StyleFunc: func() core.Style {
							return core.Style{
								Color:      a.roles().TextMuted,
								FontSize:   a.chatTextPt(uiPt(cx, 10)),
								FontWeight: core.FontWeightSemibold,
							}
						},
					},
				},
			}
		},
	})
	return core.View{TestID: "read-receipt-stack", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Animated: arrival}, Children: children}
}
