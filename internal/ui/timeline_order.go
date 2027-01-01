// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"

	"crychic/internal/theme"
	"crychic/internal/ui/format"
	"crychic/internal/ui/kit"
)

// timelineOrderBanner warns when the homeserver is delivering older messages
// out of order in the selected room's live timeline, and offers a one-click
// reload from /messages to restore topological order.
func (a *App) timelineOrderBanner(cx *core.Scope) core.Node {
	var (
		cachedRoom id.RoomID
		cachedRev  uint64
		cachedOut  bool
	)
	reloading := newKeyedValues[accountRoomKey, bool](cx)

	isOutOfOrder := func() bool {
		rid := a.selectedRoom.Get()
		if rid == "" || a.isSelectedRoomPreview() {
			return false
		}
		if a.dismissedTimelineOrder.Get(a.roomOpKey(rid)) {
			return false
		}
		return readActiveTimeline(a, func(st *state.Store) bool {
			if st.FocusedTimelines[rid][a.paneID] != nil {
				return false
			}
			rev := st.TimelineRev[rid]
			if rid != cachedRoom || rev != cachedRev {
				cachedOut = state.HasOutOfOrderTimeline(st.Timelines[rid])
				cachedRoom = rid
				cachedRev = rev
			}
			return cachedOut
		})
	}

	reloadCurrent := func() {
		rid := a.selectedRoom.Get()
		if rid == "" {
			return
		}
		reload := a.reloadTimelineFn
		if reload == nil {
			if a.matrix == nil {
				return
			}
			svc := a.matrix
			reload = func(ctx context.Context, rid id.RoomID) error { return svc.ReloadTimeline(ctx, rid, a.paneID) }
		}
		key := a.roomOpKey(rid)
		if reloading.Get(key) {
			return
		}
		reloading.Set(key, true)
		go func() {
			err := reload(context.Background(), rid)
			cx.Post(func() {
				reloading.Set(key, false)
				if err != nil {
					a.showErrorToast(err, locales.ChatTimelineOrderReloadFailed(cx, format.MatrixError(locales.For(cx), err)))
					return
				}
				a.dismissedTimelineOrder.Set(key, false)
			})
		}()
	}

	return core.Show{
		When: isOutOfOrder,
		Then: func(cx *core.Scope) core.Node {
			isBusy := func() bool {
				rid := a.selectedRoom.Get()
				if rid == "" {
					return false
				}
				return reloading.Get(a.roomOpKey(rid))
			}
			dismissBtn := a.adwIconButtonFunc(cx, lucide.X, func() string { return locales.ChatTimelineOrderDismiss(cx) }, nil, func() {
				if rid := a.selectedRoom.Get(); rid != "" {
					a.dismissedTimelineOrder.Set(a.roomOpKey(rid), true)
				}
			})
			dismissBtn.TestID = "timeline-order-dismiss"
			return core.View{
				TestID: "timeline-order-banner",
				Style: core.Style{
					FlexShrink:  core.NoShrink,
					Direction:   core.Row,
					AlignItems:  core.AlignCenter,
					Padding:     core.Edges{Left: kit.Pt(cx, 18), Top: kit.Pt(cx, 6), Right: kit.Pt(cx, 10), Bottom: kit.Pt(cx, 6)},
					Gap:         kit.Pt(cx, 10),
					Background:  theme.ColorFill,
					Borders:     core.Edges{Bottom: 1},
					BorderColor: theme.ColorHairline,
				},
				Children: []core.Node{
					core.Icon{
						SVG:   lucide.TriangleAlert(),
						Style: core.Style{FontSize: kit.Pt(cx, 16), FlexShrink: core.NoShrink, Color: theme.ColorTextSecondary},
					},
					core.View{
						Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 1},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return locales.ChatTimelineOrderTitle(cx) },
								MaxLines:    1,
								Style:       core.Style{FontSize: kit.Pt(cx, 13), FontWeight: core.FontWeightSemibold, Color: theme.ColorText},
							},
							core.Text{
								ContentFunc: func() string { return locales.ChatTimelineOrderSubtitle(cx) },
								MaxLines:    2,
								Style:       core.Style{FontSize: kit.Pt(cx, 12), Color: theme.ColorTextMuted},
							},
						},
					},
					core.View{
						Style: core.Style{FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: kit.Pt(cx, 6)},
						Children: []core.Node{
							a.adwCompactButtonBusy(cx, func() string { return locales.ChatTimelineOrderReload(cx) }, adwButtonRegular, isBusy, isBusy, reloadCurrent),
							dismissBtn,
						},
					},
				},
			}
		},
	}
}
