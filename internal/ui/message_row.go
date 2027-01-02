// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"math"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/state"
	"crychic/internal/ui/kit"
)

// MaxCells is shared across all 25 pools, in addition to visible rows.
const chatSpareCells = 64

func (a *App) chatListCell(cx *core.Scope, r core.ListRow, highlighter textview.Highlighter) core.Node {
	snapMemo := core.NewMemoFunc(cx, func() chatRowSnapshot {
		if a.chatView.modelSig == nil {
			return chatRowSnapshot{}
		}
		m := a.chatView.modelSig.Get()
		idx := r.Index()
		if m == nil || idx < 0 || idx >= len(m.Rows) {
			return chatRowSnapshot{}
		}
		return snapshotChatRow(m.Rows[idx])
	}, chatRowSnapshotEqual)

	slot := &chatRowSlot{viewportW: a.chatView.viewportWidth, memo: snapMemo, toggleGroup: a.chatView.toggleGroup}
	pool, ok := r.Type().(chatRowPool)
	if !ok {
		return a.messageRow(cx, slot, highlighter, nil)
	}
	if pool.kind >= chatRowPoolStatus || pool.compact {
		return a.messageRowForPool(cx, slot, pool, highlighter, nil)
	}

	var (
		hasBodyY     bool
		lastBodyY    core.Points
		lastHasReply bool
	)
	syncHeadBodyY := func(key string, y core.Points) {
		if key == "" || a.chatView.headBodyYs == nil {
			return
		}
		cx.Untrack(func() {
			_, defaultPadTop := a.messageRowHeadSpacing()
			existing, ok := a.chatView.headBodyYs.Get(key)
			if y == defaultPadTop {
				if ok {
					a.chatView.headBodyYs.Delete(key)
				}
				return
			}
			if !ok || existing.y != y {
				a.chatView.setHeadBodyY(key, y)
			}
		})
	}
	cx.Effect(func() {
		snap := snapMemo.Get()
		msg := snap.Msg
		if hasBodyY && !snap.Compact && snap.Key != "" && lastHasReply == (msg != nil && msg.ReplyTo != nil) {
			syncHeadBodyY(snap.Key, lastBodyY)
		}
	})
	return a.messageRowForPool(cx, slot, pool, highlighter, func(y core.Points) {
		snap := snapMemo.GetUntracked()
		if !snap.Compact && snap.Key != "" {
			hasBodyY = true
			lastBodyY = y
			lastHasReply = snap.Msg != nil && snap.Msg.ReplyTo != nil
			syncHeadBodyY(snap.Key, y)
		}
	})
}

// chatAvatarAccessory renders the sticky sender avatar overlay spanning a
// message group's rows via core.List.StickySpans / StickyAccessory.
func (a *App) chatAvatarAccessory(cx *core.Scope, r core.ListRow) core.Node {
	headMemo := core.NewMemo(cx, func() chatHeadSnapshot {
		if a.chatView.modelSig == nil {
			return chatHeadSnapshot{}
		}
		m := a.chatView.modelSig.Get()
		idx := r.Index()
		if m == nil || idx < 0 || idx >= len(m.Rows) {
			return chatHeadSnapshot{}
		}
		return snapshotChatHead(m.Rows[idx])
	})
	avatarTop := func() core.Points {
		marginTop, defaultPadTop := a.messageRowHeadSpacing()
		bodyY := a.chatView.headBodyY(headMemo.Get().HeadKey, defaultPadTop)
		return marginTop + bodyY + kit.Pt(cx, messageAvatarMarginTop)
	}
	return a.messageGroupAvatarGutter(cx, avatarTop, a.chatTimelinePadLeft, true, headMemo.Get)
}

func (a *App) messageRow(cx *core.Scope, slot *chatRowSlot, highlighter textview.Highlighter, onHeadBodyLayout func(core.Points)) core.Node {
	return a.messageRowForPool(cx, slot, slot.getUntracked().pool(), highlighter, onHeadBodyLayout)
}

type messageRowContent struct {
	cx                 *core.Scope
	pool               chatRowPool
	snapshot           func() chatRowSnapshot
	viewportW          *core.Signal[core.Points]
	highlighter        textview.Highlighter
	onHeadBodyLayout   func(core.Points)
	inThread           bool
	displayOnly        bool
	meta               func() messageMeta
	replacement        func() (messageTranslation, bool)
	translation        func() messageTranslation
	pointerEvents      func() core.PointerEvents
	selected           func() bool
	hovered            func() bool
	swipeStyle         *core.AnimatedStyle
	swipeActive        func() bool
	fade               func() core.Node
	bodyRef, senderRef *core.Ref
	onSelection        func(*core.Ref) func(core.TextSelection)
	hoveredLink        *core.Signal[string]
}

func (row *messageRowContent) message() *state.Message { return row.snapshot().Msg }

func (row *messageRowContent) availableWidth() core.Points {
	if row.viewportW == nil {
		return 0
	}
	return messageContentWidth(kit.Scale(row.cx), row.viewportW.Get())
}

func (row *messageRowContent) box() chatRowBox {
	if row.viewportW == nil {
		p := kit.Pt(row.cx, messageRowPadLeft)
		return chatRowBox{padL: p, padR: p}
	}
	return chatRowBoxLayout(kit.Scale(row.cx), row.viewportW.Get())
}

func (a *App) structuralRow(cx *core.Scope, row *messageRowContent, toggleGroup func(id.EventID)) core.Node {
	snapAt := row.snapshot
	switch row.pool.kind {
	case chatRowPoolStatus, chatRowPoolCallStatus, chatRowPoolVerificationStatus:
		return a.statusMessageRow(cx, row.pool.kind, snapAt, row.displayOnly)
	case chatRowPoolStatusGroup:
		return a.statusGroupRow(cx, row, toggleGroup)
	case chatRowPoolIgnored:
		return a.ignoredMessageRow(cx, snapAt)
	case chatRowPoolUnreadDivider:
		return a.unreadDividerRow(cx)
	case chatRowPoolDayDivider:
		return a.dayDividerRow(cx, func() int64 { return snapAt().Day })
	}
	return nil
}

func (a *App) messageRowForPool(cx *core.Scope, slot *chatRowSlot, pool chatRowPool, highlighter textview.Highlighter, onHeadBodyLayout func(core.Points)) core.Node {
	row := &messageRowContent{
		cx:   cx,
		pool: pool, snapshot: slot.get, viewportW: slot.viewportW, inThread: slot.inThread,
		highlighter: highlighter, onHeadBodyLayout: onHeadBodyLayout, pointerEvents: a.messageContentPointerEvents,
	}
	if structural := a.structuralRow(cx, row, slot.toggleGroup); structural != nil {
		return structural
	}
	a.bindMessageBodyTranslation(cx, row)
	row.meta = a.projectMessageMeta(cx, row)
	return a.interactiveMessageRow(cx, row)
}

func (a *App) messageDisplayRow(cx *core.Scope, snap chatRowSnapshot, viewportW *core.Signal[core.Points], highlighter textview.Highlighter, onHeadBodyLayout func(core.Points)) core.Node {
	row := &messageRowContent{
		cx:   cx,
		pool: snap.pool(), snapshot: func() chatRowSnapshot { return snap }, viewportW: viewportW,
		highlighter: highlighter, onHeadBodyLayout: onHeadBodyLayout, displayOnly: true,
		pointerEvents: func() core.PointerEvents { return core.PointerEventsNone },
	}
	if structural := a.structuralRow(cx, row, nil); structural != nil {
		return core.View{PointerEvents: core.PointerEventsNone, Children: []core.Node{structural}}
	}
	row.meta = a.projectMessageMeta(cx, row)
	return core.View{
		TestID:        "message-row",
		PointerEvents: core.PointerEventsNone,
		StyleFunc:     func() core.Style { return a.messageBoxStyle(row) },
		Children:      []core.Node{a.messageContents(cx, row)},
	}
}

func (a *App) messageBoxStyle(row *messageRowContent) core.Style {
	snap := row.snapshot()
	box := row.box()
	margin := core.Edges{Left: box.marginL, Right: box.marginR}
	pad := core.Edges{Left: box.padL, Right: box.padR, Bottom: a.uiPt(messageRowPadBottom)}
	if row.pool.compact {
		pad.Top = a.uiPt(2)
	} else {
		margin.Top, pad.Top = a.messageRowHeadSpacing()
	}
	var corners core.Corners
	if box.radius > 0 {
		if !row.displayOnly && row.selected() {
			if !snap.Compact || !a.isMessageSelected(snap.PrevEventID) {
				corners.TopLeft, corners.TopRight = box.radius, box.radius
			}
			if !snap.CompactNext || !a.isMessageSelected(snap.NextEventID) {
				corners.BottomLeft, corners.BottomRight = box.radius, box.radius
			}
		} else {
			corners = core.Corners{TopLeft: box.radius, TopRight: box.radius, BottomRight: box.radius, BottomLeft: box.radius}
		}
	}
	return core.Style{
		AlignSelf:   core.AlignStretch,
		Position:    core.Relative,
		Margin:      margin,
		Padding:     pad,
		CornerRadii: corners,
	}
}

func (a *App) messageDisplayAvatar(cx *core.Scope, top, inset func() core.Points, head chatHeadSnapshot) core.Node {
	view := core.View{
		PointerEvents: core.PointerEventsNone,
		StyleFunc: func() core.Style {
			left := kit.Pt(cx, messageRowPadLeft)
			if inset != nil {
				left = inset()
			}
			return core.Style{
				Position: core.Absolute,
				Left:     core.Pt(left),
				Top:      core.Pt(top()),
				Width:    core.Pt(kit.Pt(cx, messageAvatarSize)),
				Height:   core.Pt(kit.Pt(cx, messageAvatarSize)),
			}
		},
		Children: []core.Node{a.adwAvatar(
			cx,
			func() id.ContentURIString { return head.AvatarMXC },
			func() string { return head.Abbr },
			func() int { return head.ColorIdx },
			kit.Pt(cx, messageAvatarSize), kit.Pt(cx, 999), kit.Pt(cx, 14),
		)},
	}
	if head.ProfileBadge {
		view.TestID = "pmp-original-avatar"
		view.Children = append(view.Children, a.adwAvatarBadge(
			cx,
			func() id.ContentURIString { return head.AccountAvatarMXC },
			func() string { return head.AccountAbbr },
			func() int { return head.AccountColorIdx },
			kit.Pt(cx, 16), func() core.Color { return a.roles().View }, nil,
		))
	}
	return view
}

func (a *App) interactiveMessageRow(cx *core.Scope, row *messageRowContent) core.Node {
	msgAt, snapAt := row.message, row.snapshot
	rowHovered := core.NewSignal(cx, false)
	row.hovered = rowHovered.Get
	bodySelectionRef := new(core.Ref)
	senderSelectionRef := new(core.Ref)
	selectedText := core.NewLinkedSignal(cx, func() string {
		_ = snapAt().Key
		a.selection.noteTextSelection(bodySelectionRef, "")
		a.selection.noteTextSelection(senderSelectionRef, "")
		return ""
	})
	selectionBounds := core.NewLinkedSignal(cx, func() core.Bounds { _ = snapAt().Key; return core.Bounds{} })
	cx.Cleanup(func() {
		a.selection.noteTextSelection(bodySelectionRef, "")
		a.selection.noteTextSelection(senderSelectionRef, "")
	})
	updateTextSelectionFor := func(ref *core.Ref) func(core.TextSelection) {
		return func(sel core.TextSelection) {
			if sel.Text != "" && a.selection.isTouchHolding() {
				// iOS selects the word under the finger after a longer hold than
				// the row's, whether or not the row cleared the selection.
				cx.ClearTextSelection()
				return
			}
			a.selection.noteTextSelection(ref, sel.Text)
			selectedText.Set(sel.Text)
			if sel.Text == "" || sel.Bounds.Size.Height <= 0 {
				selectionBounds.Set(core.Bounds{})
				return
			}
			if vb, ok := ref.Bounds(); ok {
				b := sel.Bounds
				b.Origin.X += vb.Origin.X
				b.Origin.Y += vb.Origin.Y
				selectionBounds.Set(b)
			} else {
				selectionBounds.Set(core.Bounds{})
			}
		}
	}

	rowSelected := core.NewMemo(cx, func() bool {
		if m := msgAt(); m != nil {
			return a.isMessageSelected(m.EventID)
		}
		return false
	})
	isMsgSelected := rowSelected.Get
	row.hoveredLink = core.NewSignal(cx, "")
	contextMenuOpen := core.NewSignal(cx, false)

	var opener messageMenuOpener
	rowRef := new(core.Ref)
	swipe := a.bindMessageSwipe(cx, row, func() {
		if bounds, ok := rowRef.Bounds(); ok {
			opener.reactionsAt(core.Point{X: bounds.Origin.X + bounds.Size.Width/2, Y: bounds.Origin.Y + bounds.Size.Height/2})
		}
	})
	row.swipeActive = func() bool { return swipe.Direction.Get() != kit.SwipeNone }

	row.selected = isMsgSelected
	row.bodyRef, row.senderRef = bodySelectionRef, senderSelectionRef
	row.onSelection = updateTextSelectionFor
	rowView := core.View{
		Ref:    rowRef,
		TestID: "message-row",
		OnPress: func(e core.PressEvent) {
			if a.hasSelectedMessagesUntracked() {
				// Pointer/touch taps in selection mode are handled by the
				// timeline controller (which cancels this press). Keep OnPress
				// for keyboard / accessibility activation.
				if m := msgAt(); m != nil && m.EventID != "" {
					a.toggleMessageSelection(m.EventID)
				}
				return
			}
			if e.Pointer == core.PointerTouch || kit.IsMobilePlatform(cx) {
				a.noteInput()
				if opener.menuAt != nil {
					opener.menuAt(e.PagePosition)
				}
			}
		},
		OnMouseDown: func(e core.MouseButtonEvent) {
			if a.backMouseButton(cx, e) {
				return
			}
			a.activate()
			if e.Button == core.MouseButtonMiddle {
				a.noteInput()
				if m := msgAt(); m != nil && m.EventID != "" && !a.hasSelectedMessagesUntracked() && a.canComposeIn(m.RoomID) {
					cs := a.composerForMessage(m)
					if row.inThread {
						cs = a.threadComposer
					}
					a.startReplyToMessage(cs, m)
				}
			}
		},
		OnMouseEnter: func(core.MouseEvent) { rowHovered.Set(true) },
		OnMouseLeave: func(core.MouseEvent) { rowHovered.Set(false) },
		StyleFunc: func() core.Style {
			p := a.roles()
			bg := core.Transparent
			hoverBG := p.Hover
			menuOpen := contextMenuOpen.Get()
			composerTarget := false
			if m := msgAt(); m != nil && m.EventID != "" {
				cs := a.composer
				if row.inThread {
					cs = a.threadComposer
				}
				if cs != nil {
					if cs.replyTo != nil {
						if r := cs.replyTo.Get(); r != nil && r.EventID == m.EventID {
							composerTarget = true
						}
					}
					if !composerTarget && cs.editing != nil {
						if ed := cs.editing.Get(); ed != nil && ed.EventID == m.EventID {
							composerTarget = true
						}
					}
				}
			}
			progress := float32(0)
			if isMsgSelected() {
				progress = a.selection.back.Get()
				bg = messageSelectedBG(p).Faded(1 - progress)
				hoverBG = messageSelectedHoverBG(p).Faded(1 - progress)
				if menuOpen {
					bg = hoverBG
				}
			} else if m := msgAt(); m != nil && m.EventID != "" && a.highlightedEvent != nil && a.highlightedEvent.Get() == m.EventID {
				bg = p.Active
			} else if menuOpen || composerTarget {
				bg = p.Active
				hoverBG = p.Active
			}
			style := a.messageBoxStyle(row)
			style.Background = bg
			style.Hover = &core.Style{Background: hoverBG}
			if a.hasSelectedMessages() && !isMsgSelected() {
				style.Cursor = core.CursorPointer
			}
			if progress == 0 {
				style.Transition = kit.TransitionBg()
			}
			return style
		},
		Children: []core.Node{
			a.messageContents(cx, row),
			a.messageSelectionIndicator(row),
			a.messageSwipeIndicator(row, swipe, kit.SwipeLeft, a.swipeLeft.Get),
			a.messageSwipeIndicator(row, swipe, kit.SwipeRight, a.swipeRight.Get),
			a.messageRowSelectionBar(cx, row, selectedText, selectionBounds),
		},
	}

	swipe.Apply(&rowView)
	return a.messageRowContextMenu(cx, row, rowView, selectedText, contextMenuOpen, &opener)
}

type trailingMetaShape struct {
	key          string
	compact      bool
	meta         messageMeta
	receiptCount int
}

const trailingMetaSizeTolerance = 1.0

func shouldUpdateTrailingMetaSize(cur, next core.Size) bool {
	return math.Abs(float64(next.Width-cur.Width)) >= trailingMetaSizeTolerance ||
		math.Abs(float64(next.Height-cur.Height)) >= trailingMetaSizeTolerance
}

func newTrailingMetaSize(cx *core.Scope, row *messageRowContent) *core.LinkedSignal[core.Size] {
	shape := core.NewMemo(cx, func() trailingMetaShape {
		snap := row.snapshot()
		receiptCount := len(snap.GroupReceipts)
		if snap.Msg != nil {
			receiptCount = len(snap.Msg.Receipts)
		}
		return trailingMetaShape{
			key:          snap.Key,
			compact:      row.pool.compact,
			meta:         row.meta(),
			receiptCount: receiptCount,
		}
	})
	return core.NewLinkedSignal(cx, func() core.Size {
		_ = shape.Get()
		return core.Size{}
	})
}

func applyTrailingMetaLayout(cx *core.Scope, size *core.LinkedSignal[core.Size], b core.Bounds, estimate func() core.Size) bool {
	if b.Size.Width <= 0 || b.Size.Height <= 0 {
		return false
	}
	var cur core.Size
	cx.Untrack(func() {
		cur = size.Get()
		if cur.Width <= 0 || cur.Height <= 0 {
			est := estimate()
			if cur.Width <= 0 {
				cur.Width = est.Width
			}
			if cur.Height <= 0 {
				cur.Height = est.Height
			}
		}
	})
	if !shouldUpdateTrailingMetaSize(cur, b.Size) {
		return false
	}
	size.Set(b.Size)
	return true
}

func (a *App) messageContents(cx *core.Scope, row *messageRowContent) core.Node {
	msgAt, availableWidth := row.message, row.availableWidth
	reactions := a.messageRowReactions(cx, row)
	hasReactions := func() bool { return len(reactions()) > 0 }
	showTrailingMeta := func() bool { return row.meta().trailing }
	trailingMetaSize := newTrailingMetaSize(cx, row)
	richDoc := a.memoizedRichBodyDoc(cx, row)
	trailingMetaWidth := func() core.Points {
		if w := trailingMetaSize.Get().Width; w > 0 {
			return w
		}
		return estimateTrailingMetaWidth(kit.Scale(cx), msgAt(), row.pool.compact)
	}
	trailingMetaHeight := func() core.Points {
		if h := trailingMetaSize.Get().Height; h > 0 {
			return h
		}
		return max(kit.Pt(cx, 21), a.chatTextPt(kit.Pt(cx, 21)))
	}
	linkPreviewNode, linkPreviewVisible := a.messageLinkPreview(cx, row)
	showBodyTrailingMeta := func() bool {
		return showTrailingMeta() && !hasReactions() && !linkPreviewVisible()
	}
	showLinkPreviewTrailingMeta := func() bool {
		return showTrailingMeta() && !hasReactions() && linkPreviewVisible()
	}
	metaMode := func() trailingMetaMode {
		if !showBodyTrailingMeta() {
			return trailingMetaBeside
		}
		m := msgAt()
		if m != nil && showMessageBodyText(m) && !m.IsIgnored && !m.IsRedacted {
			if !row.usesRichBody(m) || richDoc().endsInParagraph {
				return trailingMetaInline
			}
		}
		avail := availableWidth()
		natW := a.trailingMetaContentNaturalWidth(m, avail, false)
		if !trailingMetaFitsBeside(avail, natW, trailingMetaWidth()+kit.Pt(cx, trailingMetaGap)) {
			return trailingMetaBelow
		}
		return trailingMetaBeside
	}
	linkPreviewMetaMode := func() trailingMetaMode {
		if !showLinkPreviewTrailingMeta() {
			return trailingMetaBeside
		}
		avail := availableWidth()
		natW := a.trailingMetaContentNaturalWidth(msgAt(), avail, true)
		if !trailingMetaFitsBeside(avail, natW, trailingMetaWidth()+kit.Pt(cx, trailingMetaGap)) {
			return trailingMetaBelow
		}
		return trailingMetaBeside
	}
	trailingSpacer := &core.View{
		PointerEvents: core.PointerEventsNone,
		StyleFunc: func() core.Style {
			return core.Style{
				Width:         core.Pt(trailingMetaWidth() + kit.Pt(cx, trailingMetaInlineGap)),
				Height:        core.Pt(trailingMetaHeight()),
				VerticalAlign: core.VerticalAlignMiddle,
			}
		},
	}
	receiptArrival := a.receiptArrivalStyle(cx, msgAt)
	buildTrailingMeta := func(tcx *core.Scope, modeFn func() trailingMetaMode) core.Node {
		receiptsRow := a.messageReadReceipts(tcx, row, receiptArrival)
		return core.View{
			OnLayout: func(b core.Bounds) {
				applyTrailingMetaLayout(cx, trailingMetaSize, b, func() core.Size {
					return core.Size{
						Width:  estimateTrailingMetaWidth(kit.Scale(cx), msgAt(), row.pool.compact),
						Height: max(kit.Pt(cx, 21), a.chatTextPt(kit.Pt(cx, 21))),
					}
				})
			},
			StyleFunc: func() core.Style {
				st := core.Style{
					Direction:     core.Row,
					AlignItems:    core.AlignEnd,
					FlexShrink:    core.NoShrink,
					Gap:           kit.Pt(tcx, trailingMetaGap),
					PointerEvents: row.pointerEvents(),
				}
				if modeFn != nil {
					switch modeFn() {
					case trailingMetaInline:
						st.Position = core.Absolute
						st.Right = core.Pt(0)
						st.Bottom = core.Pt(0)
					case trailingMetaBelow:
						st.AlignSelf = core.AlignEnd
					}
				}
				return st
			},
			Children: []core.Node{
				a.messageBadges(tcx, row, true),
				receiptsRow,
			},
		}
	}
	trailingMeta := core.Show{
		When: showBodyTrailingMeta,
		Then: func(tcx *core.Scope) core.Node {
			return buildTrailingMeta(tcx, metaMode)
		},
	}
	linkPreviewRow := core.Show{
		When: linkPreviewVisible,
		Then: func(*core.Scope) core.Node {
			return core.View{
				StyleFunc: func() core.Style {
					if linkPreviewMetaMode() == trailingMetaBelow {
						return core.Style{
							Direction:     core.Column,
							AlignItems:    core.AlignStretch,
							Gap:           kit.Pt(cx, 4),
							Margin:        core.Edges{Top: kit.Pt(cx, 2)},
							PointerEvents: row.pointerEvents(),
						}
					}
					st := core.Style{
						Direction:     core.Row,
						AlignItems:    core.AlignEnd,
						Margin:        core.Edges{Top: kit.Pt(cx, 2)},
						PointerEvents: row.pointerEvents(),
					}
					if showLinkPreviewTrailingMeta() {
						st.Gap = kit.Pt(cx, trailingMetaGap)
					}
					return st
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Direction: core.Column,
							FlexGrow:  1,
							MinWidth:  core.Pt(0),
						},
						Children: []core.Node{linkPreviewNode},
					},
					core.Show{
						When: showLinkPreviewTrailingMeta,
						Then: func(tcx *core.Scope) core.Node {
							return buildTrailingMeta(tcx, linkPreviewMetaMode)
						},
					},
				},
			}
		},
	}

	buildReactionMeta := func(cx *core.Scope) core.Node { return buildTrailingMeta(cx, nil) }
	reactionsRow := a.messageReactionPills(row, reactions, hasReactions, showTrailingMeta, buildReactionMeta)
	var contentColumn core.Ref
	mediaWidth := func() core.Points {
		avail := availableWidth()
		if box, ok := contentColumn.ContentBox(); ok && box.Size.Width > 0 && (avail == 0 || box.Size.Width < avail) {
			return box.Size.Width
		}
		return avail
	}

	forward := a.messageForwardLabel(cx, row)
	var translationStatus, failureBar, fade core.Node
	if !row.displayOnly {
		translationStatus = a.messageTranslationStatusRow(cx, msgAt, row.translation)
		failureBar = a.messageFailureBar(msgAt)
		fade = row.fade()
	}
	thread := a.messageThreadSummary(cx, row)
	timestamp := a.messageCompactTimestamp(row)
	return core.Group{
		a.messageReply(row),
		core.View{
			OnLayout: func(b core.Bounds) {
				if !row.pool.compact && row.onHeadBodyLayout != nil {
					row.onHeadBodyLayout(b.Origin.Y)
				}
			},
			StyleFunc: func() core.Style {
				pe := row.pointerEvents()
				if !row.displayOnly && a.hasSelectedMessages() && row.selected() {
					pe = core.PointerEventsBoxNone
				}
				s := core.Style{
					Direction:     core.Row,
					AlignItems:    core.AlignStart,
					Gap:           kit.Pt(cx, messageAvatarGap),
					PointerEvents: pe,
				}
				// A headerless emote head row still holds its avatar.
				if !row.pool.compact && emoteReplacesHeader(msgAt()) {
					s.MinHeight = core.Pt(kit.Pt(cx, messageAvatarMarginTop+messageAvatarSize))
				}
				return s
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Width:      core.Pt(kit.Pt(cx, messageAvatarSize)),
						Position:   core.Relative,
						FlexShrink: core.NoShrink,
					},
					Children: []core.Node{
						timestamp,
					},
				},
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Position: core.Relative, Overflow: core.Hidden},
					Children: []core.Node{
						core.View{
							TestID: "message-row-content",
							StyleFunc: func() core.Style {
								st := core.Style{Gap: kit.Pt(cx, 2)}
								if row.swipeStyle != nil && row.swipeActive != nil && row.swipeActive() {
									st.Animated = row.swipeStyle
								}
								return st
							},
							Children: []core.Node{
								a.messageHeader(cx, row),
								forward,
								core.View{
									StyleFunc: func() core.Style {
										mode := metaMode()
										if mode == trailingMetaBelow {
											return core.Style{
												Position:   core.Relative,
												Direction:  core.Column,
												AlignItems: core.AlignStretch,
												Gap:        kit.Pt(cx, 4),
											}
										}
										st := core.Style{
											Position:   core.Relative,
											Direction:  core.Row,
											AlignItems: core.AlignEnd,
										}
										if mode == trailingMetaBeside {
											st.Gap = kit.Pt(cx, trailingMetaGap)
										}
										return st
									},
									Children: []core.Node{
										core.View{
											Ref: &contentColumn,
											Style: core.Style{
												Direction: core.Column,
												FlexGrow:  1,
												MinWidth:  core.Pt(0),
												Gap:       kit.Pt(cx, 2),
											},
											Children: []core.Node{
												a.messageBody(cx, row, mediaWidth),
												a.messageCautionsNode(cx, msgAt),
												a.messageText(cx, row, metaMode, richDoc, trailingSpacer),
											},
										},
										trailingMeta,
									},
								},
								linkPreviewRow,
								translationStatus,
								failureBar,
								reactionsRow,
								thread,
							},
						},
						fade,
					},
				},
			},
		},
	}
}
