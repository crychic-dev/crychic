// Copyright (C) 2026 Crychic Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ui

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"maunium.net/go/mautrix/id"

	"crychic/internal/locales"
	"crychic/internal/state"
	"crychic/internal/theme"
	"crychic/internal/ui/kit"
)

const (
	deletePreviewLineHeight = core.Points(19)
	// deletePreviewMaxHeight shows ten lines of the message to delete.
	deletePreviewMaxHeight = 10 * deletePreviewLineHeight
)

func (a *App) openDeleteMessage(initial *state.Message) {
	if initial == nil {
		return
	}
	presentActionPopup(a, "delete-message", initial, func(ctl *actionPopupCtl[*state.Message]) actionPopupSpec {
		cx := ctl.Cx
		reason := core.NewSignal(cx, "")

		return actionPopupSpec{
			Title:   func() string { return locales.ModalDeleteTitle(cx) },
			Width:   kit.Pt(cx, 420),
			Padding: core.Edges{Left: kit.Pt(cx, 16), Top: kit.Pt(cx, 14), Right: kit.Pt(cx, 16), Bottom: kit.Pt(cx, 16)},
			Gap:     kit.Pt(cx, 12),
			Body: []core.Node{
				core.Text{
					ContentFunc: func() string { return locales.ModalDeleteDesc(cx) },
					Style:       core.Style{FontSize: kit.Pt(cx, 13), LineHeight: kit.Pt(cx, 19), Color: theme.ColorTextSecondary},
				},
				core.View{
					Style: core.Style{
						Direction:    core.Column,
						Gap:          kit.Pt(cx, 6),
						Padding:      kit.EdgesXY(kit.Pt(cx, 12), kit.Pt(cx, 9)),
						CornerRadius: kit.Pt(cx, 10),
						Background:   theme.ColorCard,
					},
					Children: []core.Node{
						core.View{
							Style: core.Style{Direction: core.Row},
							Children: []core.Node{
								a.adwUserPill(cx, adwUserPillOptions{
									UserID:       func() id.UserID { return ctl.Target().Sender },
									RoomID:       func() id.RoomID { return ctl.Target().RoomID },
									FallbackName: func() string { return ctl.Target().SenderName },
									TestID:       "delete-sender-pill",
								}),
							},
						},
						// The whole message wraps and scrolls past
						// deletePreviewMaxHeight; a short window shrinks it
						// first, so the actions stay reachable.
						core.Scroll{
							TestID: "delete-preview",
							Style:  core.Style{MaxHeight: core.Pt(kit.Pt(cx, deletePreviewMaxHeight)), MinHeight: core.Pt(kit.Pt(cx, deletePreviewLineHeight))},
							Children: []core.Node{
								core.Text{
									ContentFunc: func() string {
										m := ctl.Target()
										if strings.TrimSpace(m.Body) != "" {
											return m.Body
										}
										return m.MediaFilename
									},
									StyleFunc: func() core.Style {
										return core.Style{
											FontSize:   kit.Pt(cx, 13),
											LineHeight: kit.Pt(cx, deletePreviewLineHeight),
											Color:      a.roles().TextMuted,
										}
									},
								},
							},
						},
					},
				},
				a.adwBoxedList(cx,
					a.adwEntryRowFunc(cx, func() string { return locales.ModReasonLabel(cx) }, func() string { return locales.ModalDeleteReasonPlaceholder(cx) }, reason, false, ctl.Submit),
				),
			},
			ConfirmLabel: func() string { return locales.MsgDelete(cx) },
			ConfirmStyle: adwButtonDestructive,
			Prepare: func() (func(context.Context) error, func()) {
				m, svc := ctl.Target(), a.matrix
				if m == nil || svc == nil {
					return nil, nil
				}
				roomID, evtID, r := m.RoomID, m.EventID, strings.TrimSpace(reason.Get())
				return func(ctx context.Context) error {
					return svc.RedactMessage(ctx, roomID, evtID, r)
				}, nil
			},
			OnError: func(err error) bool {
				ctl.ErrText.Set(locales.ModalDeleteFailed(cx, a.inlineMatrixError(locales.For(cx), err)))
				return true
			},
		}
	})
}
