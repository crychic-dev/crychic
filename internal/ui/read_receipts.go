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
	"crychic/internal/ui/kit"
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
		w += kit.ScalePt(6, factor) + kit.ScalePt(17, factor) + core.Points(vis-1)*kit.ScalePt(13, factor)
		if n > maxVisibleReceipts {
			w += kit.ScalePt(34, factor)
		}
	}
	if compact && (m.IsEdited || m.IsPending) && !m.IsRedacted {
		if w > 0 {
			w += kit.ScalePt(trailingMetaGap, factor)
		}
		w += kit.ScalePt(44, factor)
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
			Offset:        kit.Pt(cx, 4),
			Margin:        kit.Pt(cx, 8),
			LabelFunc:     title,
			TestID:        "read-receipts",
			Tooltip:       kit.Tooltip(title),
			StartingStyle: kit.PopoverEnterStyle(cx, kit.MotionFromBelow),
			EndingStyle:   kit.PopoverExitStyle(),
			PopupStyleFunc: func() core.Style {
				p := a.roles()
				return core.Style{
					Padding:      core.All(kit.Pt(cx, 6)),
					Gap:          kit.Pt(cx, 2),
					CornerRadius: kit.Pt(cx, 10),
					Background:   p.Popover,
					BorderWidth:  1,
					BorderColor:  p.Border,
					FontFamily:   kit.OverlayFontFamily(cx),
					Shadows:      []core.BoxShadow{{Offset: core.Point{Y: kit.Pt(cx, 6)}, Blur: kit.Pt(cx, 18), Color: p.Shadow}},
					Transition:   kit.TransitionPopover(),
				}
			},
			StyleFunc: func() core.Style {
				return core.Style{
					Padding:       kit.EdgesXY(kit.Pt(cx, 3), kit.Pt(cx, 2)),
					CornerRadius:  kit.Pt(cx, 999),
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
						FontSize:   kit.Pt(cx, 11.5),
						FontWeight: core.FontWeightSemibold,
						Color:      theme.ColorTextMuted,
						Padding:    kit.EdgesXY(kit.Pt(cx, 10), kit.Pt(cx, 4)),
					},
				},
				core.Scroll{
					Style: core.Style{MaxHeight: core.Pt(kit.Pt(cx, 240)), MinWidth: core.Pt(kit.Pt(cx, 220)), MaxWidth: core.Pt(kit.Pt(cx, 280))},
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
			MinHeight:    core.Pt(kit.Pt(cx, 32)),
			Padding:      kit.EdgesXY(kit.Pt(cx, 8), kit.Pt(cx, 3)),
			Gap:          kit.Pt(cx, 8),
			CornerRadius: kit.Pt(cx, 7),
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
						kit.Pt(cx, 22), kit.Pt(cx, 999), kit.Pt(cx, 9.5),
					),
				},
			},
			core.Text{
				ContentFunc: name,
				MaxLines:    1,
				Style:       core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontSize: kit.Pt(cx, 13), Color: theme.ColorText},
			},
			core.Text{
				ContentFunc: func() string { return formatSidebarTimestamp(locales.For(cx), item().Timestamp) },
				MaxLines:    1,
				Style:       core.Style{FlexShrink: core.NoShrink, FontSize: kit.Pt(cx, 11.5), Color: theme.ColorTextSubtle},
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
			cx.StartAnimation(core.Timing(progress, 1, core.TimingConfig{Duration: kit.MotionMicro, Easing: core.BezierEasing(kit.SnappyCurve)}), nil)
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
					marginLeft = kit.Pt(cx, -4)
				}
				return core.Style{
					Width:        core.Pt(kit.Pt(cx, 17)),
					Height:       core.Pt(kit.Pt(cx, 17)),
					CornerRadius: kit.Pt(cx, 999),
					BorderWidth:  kit.Pt(cx, 1.5),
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
					kit.Pt(cx, 14), kit.Pt(cx, 999), kit.Pt(cx, 8.5),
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
						Height:         core.Pt(max(kit.Pt(cx, 17), a.chatTextPt(kit.Pt(cx, 17)))),
						Padding:        kit.EdgesXY(kit.Pt(cx, 5), 0),
						Margin:         core.Edges{Left: kit.Pt(cx, 3)},
						CornerRadius:   kit.Pt(cx, 999),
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
								FontSize:   a.chatTextPt(kit.Pt(cx, 10)),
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
